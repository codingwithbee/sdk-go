package bee

// Values reported by VersionInfo.Backend.
const (
	// BackendCLI identifies a client using the bee-cli command line frontend.
	BackendCLI = "cli"
	// BackendAPI identifies a client using the Bee HTTP API.
	BackendAPI = "api"
)

// Frontend slugs used by the Bee distribution endpoints.
const (
	// FrontendCLI is the distribution slug of the command line frontend.
	FrontendCLI = "bee-cli"
	// FrontendAPI is the distribution slug of the HTTP API frontend.
	FrontendAPI = "bee-api"
)

// Defaults used by NewClient, UseCli and UseApi.
const (
	// DefaultCLICommand is the command used when UseCli receives an empty name.
	DefaultCLICommand = "bee-cli"
	// DefaultAPIBaseURL is the HTTP API base URL used when UseApi receives an
	// empty value.
	DefaultAPIBaseURL = "http://127.0.0.1:8787"
)

// VersionInfo describes the selected frontend and its bundled agent.
type VersionInfo struct {
	// Frontend is the distribution slug of the selected frontend, for example
	// "bee-cli" or "bee-api".
	Frontend string `json:"frontend"`
	// Version is the frontend package version.
	Version string `json:"version"`
	// AgentVersion is the version of the embedded Bee agent.
	AgentVersion string `json:"agent_version"`
	// Backend is either BackendCLI or BackendAPI.
	Backend string `json:"backend"`
}

// Workspace is a registered Bee workspace.
type Workspace struct {
	// ID is the backend identifier. The CLI does not expose workspace ids, so
	// in CLI mode the workspace name is used instead.
	ID string `json:"id"`
	// Name is the unique, case-insensitive workspace name.
	Name string `json:"name"`
	// Directories are the absolute directories that belong to the workspace.
	Directories []string `json:"directories"`
}

// Chat is a conversation stored in a workspace.
type Chat struct {
	// ID is the stable conversation identifier.
	ID string `json:"id"`
	// WorkspaceID identifies the owning workspace. In CLI mode this is the
	// workspace reference accepted by the CLI (typically its name or path).
	WorkspaceID string `json:"workspace_id"`
	// Title is the user-visible conversation title.
	Title string `json:"title"`
}

// MessageOptions customizes a SendMessage or StreamMessage call.
type MessageOptions struct {
	// Provider overrides the active provider for the request.
	Provider string `json:"provider,omitempty"`
	// Model overrides the active model for the request.
	Model string `json:"model,omitempty"`
	// Yes approves dangerous tool calls without prompting. It maps to --yes in
	// CLI mode and auto_approve in API mode.
	Yes bool `json:"yes,omitempty"`
	// Images are image file paths attached to the prompt.
	Images []string `json:"images,omitempty"`
}

// MessageResult is the outcome of a completed SendMessage call.
type MessageResult struct {
	// ChatID is the conversation the message was sent to.
	ChatID string `json:"chat_id"`
	// Text is the concatenated assistant text produced by the run.
	Text string `json:"text"`
	// Events contains every bee.stream event emitted by the run, including the
	// terminal done event.
	Events []StreamEvent `json:"events"`
}

// StreamEvent is one bee.stream v1 event.
//
// Data is the complete decoded event object, so callers can inspect fields
// that are not represented by dedicated Go types (usage, tool payloads,
// notices, and so on). Type is a convenience copy of Data["type"].
type StreamEvent struct {
	// Type is the bee.stream event type, for example "message_delta" or
	// "done".
	Type string `json:"type"`
	// Data is the complete decoded event object.
	Data map[string]any `json:"data"`
}

// UpdateInfo describes whether a newer frontend or agent release is available.
type UpdateInfo struct {
	// Available reports whether the remote frontend or agent version differs
	// from the local version.
	Available bool `json:"available"`
	// Frontend is the distribution slug being checked, for example "bee-cli".
	Frontend string `json:"frontend"`
	// CurrentVersion is the installed frontend version.
	CurrentVersion string `json:"current_version"`
	// LatestVersion is the published frontend version.
	LatestVersion string `json:"latest_version"`
	// CurrentAgentVersion is the agent version bundled with the installed
	// frontend.
	CurrentAgentVersion string `json:"current_agent_version"`
	// LatestAgentVersion is the published agent version.
	LatestAgentVersion string `json:"latest_agent_version"`
	// DownloadURL is the optional direct download location for the update.
	DownloadURL string `json:"download_url,omitempty"`
}

// UpdateProgress reports installation progress. Phase is "downloading" or
// "installing"; Total is zero when the backend does not know the total size.
type UpdateProgress struct {
	// Phase is the current update phase: "downloading" or "installing".
	Phase string `json:"phase"`
	// Received is the number of bytes downloaded or processed so far.
	Received int64 `json:"received"`
	// Total is the expected number of bytes, or zero when unknown.
	Total int64 `json:"total,omitempty"`
}

// UpdateResult is the outcome of an Update call.
type UpdateResult struct {
	// Updated reports whether the frontend or agent was changed.
	Updated bool `json:"updated"`
	// RestartRequired reports whether the process must restart to use the new
	// version.
	RestartRequired bool `json:"restart_required"`
	// Version is the installed version after the update.
	Version string `json:"version"`
	// Message is an optional human-readable detail from the backend.
	Message string `json:"message,omitempty"`
}

// ConversationImportResult reports how a conversation export was imported.
type ConversationImportResult struct {
	// ChatID is the conversation that received the messages.
	ChatID string `json:"chat_id"`
	// Format is the detected export format.
	Format string `json:"format"`
	// Imported is the number of messages accepted.
	Imported int64 `json:"imported"`
	// Skipped is the number of messages or events ignored.
	Skipped int64 `json:"skipped"`
}

// CompactionModel is the provider/model selected for conversation compaction.
type CompactionModel struct {
	// Provider is the provider id; empty means use the active model.
	Provider string `json:"provider"`
	// Model is the model id; empty means use the active model.
	Model string `json:"model"`
}

// UsageModel is one model's usage for a day.
type UsageModel struct {
	Tokens            int64   `json:"tokens"`
	Cost              float64 `json:"cost"`
	InputTokens       int64   `json:"input_tokens"`
	OutputTokens      int64   `json:"output_tokens"`
	CachedInputTokens int64   `json:"cached_input_tokens"`
}

// UsageDay is one day of the usage ledger.
type UsageDay struct {
	Date              string                `json:"date"`
	Tokens            int64                 `json:"tokens"`
	Cost              float64               `json:"cost"`
	InputTokens       int64                 `json:"input_tokens"`
	OutputTokens      int64                 `json:"output_tokens"`
	CachedInputTokens int64                 `json:"cached_input_tokens"`
	Models            map[string]UsageModel `json:"models"`
}

// UsageSummary is the shared usage ledger returned by both backends.
type UsageSummary struct {
	Tokens            int64      `json:"tokens"`
	Cost              float64    `json:"cost"`
	InputTokens       int64      `json:"input_tokens"`
	OutputTokens      int64      `json:"output_tokens"`
	CachedInputTokens int64      `json:"cached_input_tokens"`
	Models            []string   `json:"models"`
	Days              []UsageDay `json:"days"`
}

// PromptSummary is one entry of ListPrompts. It carries the prompt metadata
// without the prompt body.
type PromptSummary struct {
	// Key is the unique prompt identifier, for example "bee-assistant" or
	// "custom-instructions".
	Key string `json:"key"`
	// Label is the human-readable prompt name.
	Label string `json:"label"`
	// IsProtected reports whether the prompt can only be edited or reset from
	// the GUI. Protected prompts are readable from every frontend.
	IsProtected bool `json:"is_protected"`
	// Builtin reports whether the prompt ships with the agent.
	Builtin bool `json:"builtin"`
	// UpdatedAt is the last modification timestamp reported by the backend.
	UpdatedAt string `json:"updated_at"`
}

// Prompt is a full prompt, including its body. It is returned by GetPrompt,
// CreatePrompt and UpdatePrompt; ListPrompts returns PromptSummary values
// without the body.
type Prompt struct {
	// Key is the unique prompt identifier, for example "bee-assistant" or
	// "custom-instructions".
	Key string `json:"key"`
	// Label is the human-readable prompt name.
	Label string `json:"label"`
	// Prompt is the prompt body.
	Prompt string `json:"prompt"`
	// IsProtected reports whether the prompt can only be edited or reset from
	// the GUI. Protected prompts are readable from every frontend.
	IsProtected bool `json:"is_protected"`
	// Builtin reports whether the prompt ships with the agent. Built-in
	// prompts cannot be deleted.
	Builtin bool `json:"builtin"`
	// UpdatedAt is the last modification timestamp reported by the backend.
	UpdatedAt string `json:"updated_at"`
}
