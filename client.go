// Package bee is the official Go client for the Bee ecosystem.
//
// A Client talks to one Bee frontend at a time. Two backends are supported:
// the bee-cli command line frontend and the Bee HTTP API. Both expose the same
// methods and return the same DTOs, so applications can switch transports at
// runtime without changing their business logic.
//
//	c := bee.NewClient(bee.WithAPI("http://127.0.0.1:8787"))
//	tools, err := c.ListTools(ctx)
//
// The package owns no agent state: workspaces, chats and updates are stored and
// performed by the selected backend.
package bee

import (
	"context"
	"net/http"
	"strings"
	"sync"
)

type backendMode int

const (
	backendCLI backendMode = iota
	backendAPI
)

// Client is a transport-switchable Bee SDK client. It is safe for concurrent
// use; switching backends replaces the transport for subsequent calls.
type Client struct {
	mu         sync.RWMutex
	mode       backendMode
	cliCommand string
	apiBaseURL string
	httpClient *http.Client
	transport  transport
}

// Option configures a Client during NewClient.
type Option func(*Client)

// WithCLI selects the command line backend and sets the command to execute.
// An empty command keeps the default ("bee-cli").
func WithCLI(command string) Option {
	return func(c *Client) {
		c.configureCLI(command)
	}
}

// WithAPI selects the HTTP API backend and sets its base URL. An empty URL
// keeps the default ("http://127.0.0.1:8787").
func WithAPI(baseURL string) Option {
	return func(c *Client) {
		c.configureAPI(baseURL)
	}
}

// WithHTTPClient sets the HTTP client used by API mode. A nil client restores a
// fresh default client. The client is not mutated by the SDK.
func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		if client == nil {
			client = &http.Client{}
		}
		c.httpClient = client
	}
}

// NewClient creates a Client. With no options it uses the CLI backend with the
// default "bee-cli" command. Options are applied in order, so the last backend
// option wins.
func NewClient(options ...Option) *Client {
	c := &Client{
		mode:       backendCLI,
		cliCommand: DefaultCLICommand,
		apiBaseURL: DefaultAPIBaseURL,
		httpClient: &http.Client{},
	}
	for _, option := range options {
		if option != nil {
			option(c)
		}
	}
	c.mu.Lock()
	c.transport = c.newTransportLocked()
	c.mu.Unlock()
	return c
}

// UseCli switches to the CLI backend and resets the transport. An empty
// command keeps the default "bee-cli". It returns the receiver for chaining.
func (c *Client) UseCli(command string) *Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mode = backendCLI
	c.cliCommand = normalizeCommand(command)
	c.transport = newCLITransport(c.cliCommand)
	return c
}

// UseApi switches to the HTTP API backend and resets the transport. An empty
// base URL keeps the default "http://127.0.0.1:8787". Trailing slashes are
// removed. It returns the receiver for chaining.
func (c *Client) UseApi(baseURL string) *Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mode = backendAPI
	c.apiBaseURL = normalizeBaseURL(baseURL)
	if c.httpClient == nil {
		c.httpClient = &http.Client{}
	}
	c.transport = newAPITransport(c.apiBaseURL, c.httpClient)
	return c
}

// Version returns the selected frontend and embedded agent versions.
func (c *Client) Version(ctx context.Context) (VersionInfo, error) {
	return c.currentTransport().Version(nonNilContext(ctx))
}

// ListTools returns the sorted names of the tools available to the selected
// frontend's agent.
func (c *Client) ListTools(ctx context.Context) ([]string, error) {
	return c.currentTransport().ListTools(nonNilContext(ctx))
}

// ListWorkspaces returns every registered workspace.
func (c *Client) ListWorkspaces(ctx context.Context) ([]Workspace, error) {
	return c.currentTransport().ListWorkspaces(nonNilContext(ctx))
}

// CreateWorkspace registers a workspace. At least one directory is required in
// CLI mode; the first directory becomes the workspace root and additional
// directories are attached to it.
func (c *Client) CreateWorkspace(ctx context.Context, name string, directories []string) (Workspace, error) {
	return c.currentTransport().CreateWorkspace(nonNilContext(ctx), name, directories)
}

// DeleteWorkspace removes a workspace registration by id or name. Files on disk
// are kept.
func (c *Client) DeleteWorkspace(ctx context.Context, idOrName string) error {
	return c.currentTransport().DeleteWorkspace(nonNilContext(ctx), idOrName)
}

// ListChats returns the chats that belong to a workspace, addressed by id or
// name.
func (c *Client) ListChats(ctx context.Context, workspace string) ([]Chat, error) {
	return c.currentTransport().ListChats(nonNilContext(ctx), workspace)
}

// CreateChat creates a conversation explicitly. An empty title lets the backend
// choose its default.
func (c *Client) CreateChat(ctx context.Context, workspace, title string) (Chat, error) {
	return c.currentTransport().CreateChat(nonNilContext(ctx), workspace, title)
}

// GetChat returns the conversation metadata for chatID.
func (c *Client) GetChat(ctx context.Context, chatID string) (Chat, error) {
	return c.currentTransport().GetChat(nonNilContext(ctx), chatID)
}

// DeleteChat deletes a conversation and its transcript.
func (c *Client) DeleteChat(ctx context.Context, chatID string) error {
	return c.currentTransport().DeleteChat(nonNilContext(ctx), chatID)
}

// SendMessage sends a prompt to an existing conversation and waits for the run
// to complete. The returned MessageResult contains the assistant text and every
// stream event emitted by the backend.
func (c *Client) SendMessage(ctx context.Context, chatID, prompt string, options MessageOptions) (MessageResult, error) {
	return c.currentTransport().SendMessage(nonNilContext(ctx), chatID, prompt, options)
}

// StreamMessage sends a prompt and invokes onEvent for every bee.stream event as
// it arrives. It returns when the run finishes or the context is cancelled. A
// nil callback is allowed and simply drains the stream.
func (c *Client) StreamMessage(ctx context.Context, chatID, prompt string, onEvent func(StreamEvent)) error {
	return c.currentTransport().StreamMessage(nonNilContext(ctx), chatID, prompt, onEvent)
}

// ImportConversation appends a conversation export to an existing chat. The
// content may be UTF-8 JSON/JSONL or compressed bytes; the backend detects the
// format unless format is explicit.
func (c *Client) ImportConversation(ctx context.Context, chatID string, content []byte, format string) (ConversationImportResult, error) {
	return c.currentTransport().ImportConversation(nonNilContext(ctx), chatID, content, format)
}

// Usage returns the shared daily token/cost usage ledger.
func (c *Client) Usage(ctx context.Context) (UsageSummary, error) {
	return c.currentTransport().Usage(nonNilContext(ctx))
}

// SetCompactionModel selects a dedicated provider/model for compaction.
func (c *Client) SetCompactionModel(ctx context.Context, provider, model string) (CompactionModel, error) {
	return c.currentTransport().SetCompactionModel(nonNilContext(ctx), provider, model)
}

// ResetCompactionModel makes compaction use the active conversation model.
func (c *Client) ResetCompactionModel(ctx context.Context) (CompactionModel, error) {
	return c.currentTransport().ResetCompactionModel(nonNilContext(ctx))
}

// ListPrompts returns every prompt summary. Summaries carry the prompt metadata
// but not the prompt body.
func (c *Client) ListPrompts(ctx context.Context) ([]PromptSummary, error) {
	return c.currentTransport().ListPrompts(nonNilContext(ctx))
}

// GetPrompt returns the full prompt stored under key. A missing prompt is an
// error; it is never created implicitly.
func (c *Client) GetPrompt(ctx context.Context, key string) (Prompt, error) {
	return c.currentTransport().GetPrompt(nonNilContext(ctx), key)
}

// CreatePrompt creates a prompt with key and body. An empty label lets the
// backend use its default. Creating a prompt never produces a protected prompt.
func (c *Client) CreatePrompt(ctx context.Context, key, prompt, label string) (Prompt, error) {
	return c.currentTransport().CreatePrompt(nonNilContext(ctx), key, prompt, label)
}

// UpdatePrompt replaces the body of the prompt stored under key. An empty
// label keeps the existing label. The protection flag is preserved. Built-in
// and protected prompts are rejected by the backend.
func (c *Client) UpdatePrompt(ctx context.Context, key, prompt, label string) (Prompt, error) {
	return c.currentTransport().UpdatePrompt(nonNilContext(ctx), key, prompt, label)
}

// DeletePrompt removes the prompt stored under key. Built-in and protected
// prompts are rejected by the backend.
func (c *Client) DeletePrompt(ctx context.Context, key string) error {
	return c.currentTransport().DeletePrompt(nonNilContext(ctx), key)
}

// CheckUpdate asks the selected backend whether a newer frontend or agent
// release is published. The backend is the only component that contacts the
// distribution service.
func (c *Client) CheckUpdate(ctx context.Context) (UpdateInfo, error) {
	return c.currentTransport().CheckUpdate(nonNilContext(ctx))
}

// Update asks the selected backend to install the latest release and reports
// progress through onProgress when the backend emits it. A nil callback is
// allowed.
func (c *Client) Update(ctx context.Context, onProgress func(UpdateProgress)) (UpdateResult, error) {
	return c.currentTransport().Update(nonNilContext(ctx), onProgress)
}

// currentTransport snapshots the active transport under a read lock so a
// concurrent UseCli/UseApi call cannot race with an in-flight request. It also
// lazily initializes the transport for a zero-value Client.
func (c *Client) currentTransport() transport {
	c.mu.RLock()
	active := c.transport
	c.mu.RUnlock()
	if active != nil {
		return active
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.transport == nil {
		if c.httpClient == nil {
			c.httpClient = &http.Client{}
		}
		c.transport = c.newTransportLocked()
	}
	return c.transport
}

// newTransportLocked builds the transport matching the configured backend.
// The caller must hold c.mu.
func (c *Client) newTransportLocked() transport {
	if c.mode == backendAPI {
		return newAPITransport(c.apiBaseURL, c.httpClient)
	}
	return newCLITransport(c.cliCommand)
}

// configureCLI updates configuration without building a transport; NewClient
// builds it once after applying every option.
func (c *Client) configureCLI(command string) {
	c.mode = backendCLI
	c.cliCommand = normalizeCommand(command)
}

// configureAPI updates configuration without building a transport.
func (c *Client) configureAPI(baseURL string) {
	c.mode = backendAPI
	c.apiBaseURL = normalizeBaseURL(baseURL)
}

// normalizeCommand trims surrounding whitespace and applies the default.
func normalizeCommand(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return DefaultCLICommand
	}
	return command
}

// normalizeBaseURL trims whitespace, applies the default and removes trailing
// slashes.
func normalizeBaseURL(baseURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return DefaultAPIBaseURL
	}
	return strings.TrimRight(baseURL, "/")
}

// nonNilContext treats a nil context as context.Background, keeping the SDK
// panic-free even for defensive callers.
func nonNilContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}
