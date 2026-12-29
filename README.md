# Bee Go SDK

Official Go client for the Bee ecosystem. The module is
`github.com/codingwithbee/sdk-go` and the package is `bee`.

The SDK is a transport client: it owns no agent state, storage, provider
configuration or update logic. Every operation is delegated to one selectable
backend:

- **CLI mode** runs the `bee-cli` command line frontend with `--json` and parses
  its JSON / NDJSON output.
- **API mode** calls the Bee HTTP API under `/v1`.

Both backends expose the same methods and DTOs, so an application can switch at
runtime without changing its logic.

## Install

```console
$ go get github.com/codingwithbee/sdk-go
```

```go
import bee "github.com/codingwithbee/sdk-go"
```

Requires Go 1.22 or newer. The SDK uses only the standard library.

## Quick start

### CLI mode (default)

```go
package main

import (
	"context"
	"fmt"
	"log"

	bee "github.com/codingwithbee/sdk-go"
)

func main() {
	ctx := context.Background()
	client := bee.NewClient() // bee-cli, CLI mode

	version, err := client.Version(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s %s (agent %s)\n", version.Frontend, version.Version, version.AgentVersion)

	tools, err := client.ListTools(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(tools)
}
```

Use a different command, for example an absolute path or a wrapper:

```go
client := bee.NewClient(bee.WithCLI("/opt/bee/bin/bee-cli"))
// or
client.UseCli("/opt/bee/bin/bee-cli")
```

### API mode

```go
client := bee.NewClient(bee.WithAPI("http://127.0.0.1:8787"))
// or, with the default URL:
client := bee.NewClient().UseApi("")
```

A base URL may include the `/v1` suffix; the SDK does not duplicate it.

### Switching backends

```go
client := bee.NewClient().
	UseApi("http://127.0.0.1:8787")

// ...later...
client.UseCli("bee-cli")
```

`UseCli` and `UseApi` always return the client and reset the active transport.
The `Client` is safe for concurrent use; in-flight calls keep the transport they
started with.

## Function reference

```go
func NewClient(options ...Option) *Client

func (c *Client) UseCli(command string) *Client
func (c *Client) UseApi(baseURL string) *Client

func (c *Client) Version(ctx context.Context) (VersionInfo, error)
func (c *Client) ListTools(ctx context.Context) ([]string, error)

func (c *Client) ListWorkspaces(ctx context.Context) ([]Workspace, error)
func (c *Client) CreateWorkspace(ctx context.Context, name string, directories []string) (Workspace, error)
func (c *Client) DeleteWorkspace(ctx context.Context, idOrName string) error

func (c *Client) ListChats(ctx context.Context, workspace string) ([]Chat, error)
func (c *Client) CreateChat(ctx context.Context, workspace, title string) (Chat, error)
func (c *Client) GetChat(ctx context.Context, chatID string) (Chat, error)
func (c *Client) DeleteChat(ctx context.Context, chatID string) error

func (c *Client) SendMessage(ctx context.Context, chatID, prompt string, options MessageOptions) (MessageResult, error)
func (c *Client) StreamMessage(ctx context.Context, chatID, prompt string, onEvent func(StreamEvent)) error

func (c *Client) ImportConversation(ctx context.Context, chatID string, content []byte, format string) (ConversationImportResult, error)
func (c *Client) Usage(ctx context.Context) (UsageSummary, error)
func (c *Client) SetCompactionModel(ctx context.Context, provider, model string) (CompactionModel, error)
func (c *Client) ResetCompactionModel(ctx context.Context) (CompactionModel, error)

func (c *Client) ListPrompts(ctx context.Context) ([]PromptSummary, error)
func (c *Client) GetPrompt(ctx context.Context, key string) (Prompt, error)
func (c *Client) CreatePrompt(ctx context.Context, key, prompt, label string) (Prompt, error)
func (c *Client) UpdatePrompt(ctx context.Context, key, prompt, label string) (Prompt, error)
func (c *Client) DeletePrompt(ctx context.Context, key string) error

func (c *Client) CheckUpdate(ctx context.Context) (UpdateInfo, error)
func (c *Client) Update(ctx context.Context, onProgress func(UpdateProgress)) (UpdateResult, error)
```

Options:

```go
func WithCLI(command string) Option
func WithAPI(baseURL string) Option
func WithHTTPClient(client *http.Client) Option
```

Backend mapping:

| Operation | CLI | API |
| --- | --- | --- |
| `Version` | `bee-cli --version` | `GET /v1/version` |
| `ListTools` | `--list-tools --json` | `GET /v1/tools` |
| `ListWorkspaces` | `--list-workspaces --json` | `GET /v1/workspaces` |
| `CreateWorkspace` | `--create-workspace <dir[0]> --name ... --directory ...` | `POST /v1/workspaces` `{name,path,directories}` |
| `DeleteWorkspace` | `--delete-workspace <idOrName> --json` | `DELETE /v1/workspaces/{idOrName}` |
| `ListChats` | `--list-chats --workspace ... --json` | `GET /v1/chats?workspace=...` |
| `CreateChat` | `--create-chat --workspace ... --name ... --json` | `POST /v1/chats` `{workspace,title}` |
| `GetChat` | `--show-chat <id> --json` | `GET /v1/chats/{id}` |
| `DeleteChat` | `--delete-chat <id> --json` | `DELETE /v1/chats/{id}` |
| `SendMessage` | `--prompt ... --chat ... --json` | `POST /v1/chats/{id}/messages` |
| `StreamMessage` | same, NDJSON | `POST /v1/chats/{id}/messages/stream` |
| `ImportConversation` | `--import-conversation <temp file> --chat ... --conversation-format ... --json` | `POST /v1/chats/{id}/import` `{content_base64,format}` |
| `Usage` | `--usage --json` | `GET /v1/usage` |
| `SetCompactionModel` | `--set-compaction-model provider:model --json` | `PUT /v1/settings/compaction-model` |
| `ResetCompactionModel` | `--reset-compaction-model --json` | `DELETE /v1/settings/compaction-model` |
| `ListPrompts` | `--list-prompts --json` | `GET /v1/prompts` |
| `GetPrompt` | `--get-prompt <key> --json` | `GET /v1/prompts/{key}` |
| `CreatePrompt` | `--create-prompt <key> --prompt-text <prompt> [--prompt-label <label>] --json` | `POST /v1/prompts` `{key,prompt,label?}` |
| `UpdatePrompt` | `--update-prompt <key> --prompt-text <prompt> [--prompt-label <label>] --json` | `PUT /v1/prompts/{key}` `{prompt,label?}` |
| `DeletePrompt` | `--delete-prompt <key> --json` | `DELETE /v1/prompts/{key}` |
| `CheckUpdate` | `--check-update --json` | `GET /v1/update` |
| `Update` | `--update --json` | `POST /v1/update` |

Defaults are `bee-cli`, `http://127.0.0.1:8787`, and a fresh `http.Client`.
The default backend is CLI.

## Types

| Type | Fields |
| --- | --- |
| `VersionInfo` | `Frontend`, `Version`, `AgentVersion`, `Backend` |
| `Workspace` | `ID`, `Name`, `Directories` |
| `Chat` | `ID`, `WorkspaceID`, `Title` |
| `MessageOptions` | `Provider`, `Model`, `Yes`, `Images` |
| `MessageResult` | `ChatID`, `Text`, `Events` |
| `StreamEvent` | `Type`, `Data` (complete `bee.stream` v1 object) |
| `UpdateInfo` | `Available`, `Frontend`, `CurrentVersion`, `LatestVersion`, `CurrentAgentVersion`, `LatestAgentVersion`, `DownloadURL` |
| `UpdateProgress` | `Phase`, `Received`, `Total` |
| `UpdateResult` | `Updated`, `RestartRequired`, `Version`, `Message` |
| `ConversationImportResult` | `ChatID`, `Format`, `Imported`, `Skipped` |
| `CompactionModel` | `Provider`, `Model` |
| `UsageModel` | `Tokens`, `Cost`, `InputTokens`, `OutputTokens`, `CachedInputTokens` |
| `UsageDay` | `Date`, totals, `Models` (`map[string]UsageModel`) |
| `UsageSummary` | `Tokens`, `Cost`, `InputTokens`, `OutputTokens`, `CachedInputTokens`, `Models`, `Days` |
| `PromptSummary` | `Key`, `Label`, `IsProtected`, `Builtin`, `UpdatedAt` |
| `Prompt` | `Key`, `Label`, `Prompt`, `IsProtected`, `Builtin`, `UpdatedAt` |

`VersionInfo.Backend` is `"cli"` or `"api"`. The CLI reports frontend
`"bee-cli"` and the API reports `"bee-api"`.

## Examples

### Workspaces and chats

```go
workspace, err := client.CreateWorkspace(ctx, "Demo", []string{"/work/demo", "/work/shared"})
if err != nil {
	return err
}

chat, err := client.CreateChat(ctx, workspace.ID, "Planning")
if err != nil {
	return err
}

defer client.DeleteChat(ctx, chat.ID)
```

In CLI mode workspace IDs are names because the CLI does not expose workspace
IDs. `DeleteWorkspace` accepts either an ID or a name in both modes.

### Send a message

```go
result, err := client.SendMessage(ctx, chat.ID, "Summarize the repository", bee.MessageOptions{
	Provider: "deepseek",
	Model:    "deepseek-chat",
	Yes:      true,
	Images:   []string{"/tmp/screenshot.png"},
})
if err != nil {
	return err
}

fmt.Println(result.Text)
for _, event := range result.Events {
	fmt.Println(event.Type)
}
```

`Yes` maps to `--yes` in CLI mode and `auto_approve` in API mode. `Images` are
repeated `--image` flags in CLI mode and the `images` array in API mode.

### Stream a message

```go
err := client.StreamMessage(ctx, chat.ID, "Explain the build", func(event bee.StreamEvent) {
	switch event.Type {
	case "message_delta":
		fmt.Print(event.Data["text"])
	case "tool_start":
		fmt.Println("\n[tool]", event.Data["tool"])
	case "done":
		fmt.Println()
	}
})
if err != nil {
	return err
}
```

`StreamMessage` invokes the callback for each `bee.stream` v1 event as it
arrives, including the terminal `done` event. A nil callback drains the stream.
Message options are not part of the `streamMessage` contract; use
`SendMessage` when provider/model/approval/image overrides are needed.

### Prompt management

```go
prompts, err := client.ListPrompts(ctx)
if err != nil {
	return err
}
for _, summary := range prompts {
	fmt.Println(summary.Key, summary.Label, summary.IsProtected, summary.Builtin)
}

prompt, err := client.CreatePrompt(ctx, "custom-instructions", "Answer in Spanish.", "Custom instructions")
if err != nil {
	return err
}
fmt.Println(prompt.Prompt)

prompt, err = client.UpdatePrompt(ctx, "custom-instructions", "Answer briefly in Spanish.", "")
if err != nil {
	return err
}
// prompt.Label still holds "Custom instructions": an empty label keeps it.

if err := client.DeletePrompt(ctx, "custom-instructions"); err != nil {
	return err
}
```

`ListPrompts` returns summaries without the prompt body; `GetPrompt`,
`CreatePrompt` and `UpdatePrompt` return the full `Prompt`. A missing prompt is
an error for `GetPrompt`, `UpdatePrompt` and `DeletePrompt`; it is never
created implicitly.

Prompt keys are unique, case-sensitive identifiers of 1–50 characters using
letters, digits, `-` or `_`, starting with a letter or digit. Invalid keys are
rejected by the backend on create, update, get and delete.

Protected prompts are readable through the SDK, CLI and API, but create,
update and delete requests for them are rejected: an `APIError` with status
`403` in API mode, or a `CLIError` in CLI mode. Only the GUI can edit or reset
protected prompts. Creating a prompt never produces a protected prompt, and
updating preserves the existing protection flag. Built-in prompts cannot be
deleted.

An empty label omits `--prompt-label` in CLI mode and is omitted from the
request body in API mode, so `UpdatePrompt` keeps the existing label.

### Update check and installation

```go
info, err := client.CheckUpdate(ctx)
if err != nil {
	return err
}
if !info.Available {
	return nil
}

fmt.Printf("updating %s %s -> %s\n", info.Frontend, info.CurrentVersion, info.LatestVersion)
result, err := client.Update(ctx, func(progress bee.UpdateProgress) {
	if progress.Total > 0 {
		fmt.Printf("\r%s %d/%d", progress.Phase, progress.Received, progress.Total)
	} else {
		fmt.Printf("\r%s %d", progress.Phase, progress.Received)
	}
})
if err != nil {
	return err
}
fmt.Println()
if result.RestartRequired {
	fmt.Println("restart the frontend to use", result.Version)
}
```

### Context and cancellation

Every method takes a `context.Context`. Cancellation stops the HTTP request or
the child `bee-cli` process and returns the context error:

```go
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()

_, err := client.SendMessage(ctx, chat.ID, "Long task", bee.MessageOptions{})
if errors.Is(err, context.DeadlineExceeded) {
	// cancelled
}
```

A nil context is treated as `context.Background()`.

### Errors

The SDK returns typed errors, so callers can branch on stable backend data
without parsing strings:

```go
var apiErr *bee.APIError
if errors.As(err, &apiErr) {
	fmt.Println(apiErr.Status, apiErr.Code, apiErr.Message)
}

var cliErr *bee.CLIError
if errors.As(err, &cliErr) {
	fmt.Println(cliErr.Command, cliErr.ExitCode, cliErr.Message)
}
```

- `APIError` carries `Status`, `Code`, `Message`, optional `Details`, and an
  underlying `Cause` for transport/decoding failures.
- `CLIError` carries `Command`, `ExitCode`, `Message`, captured `Stderr`, and an
  underlying `Cause`. `ExitCode` is `-1` when the SDK rejected an argument before
  starting the process.

Malformed backend output is reported as the matching typed error
(`invalid_response` / `invalid bee.stream output`), never as a panic.

## Update semantics and limitations

- Update checking and installation are performed **by the selected backend**.
  The SDK never downloads artifacts itself. CLI mode runs
  `bee-cli --check-update --json` / `--update --json`; API mode calls
  `GET /v1/update` / `POST /v1/update`.
- The backend queries `https://codewithbee.com/api/version/{bee|bee-cli|bee-api}`.
  CLI mode uses the `bee-cli` slug; API mode uses `bee-api`.
- `UpdateInfo.Available` is true when the published frontend version or agent
  version differs from the current one. An explicit `true` from the backend is
  preserved (it may represent a build-only update); an explicit `false` is
  corrected when the versions differ.
- Progress phases are `"downloading"` and `"installing"`. `UpdateProgress.Total`
  is `0` when the backend does not report a total. Progress callbacks are best
  effort and may not fire for very fast or non-streaming backends.
- `UpdateResult.RestartRequired` means the frontend process (or the GUI/CLI
  that embeds it) must restart before the new version is active.
- The SDK does not expose build numbers, checksums or release notes. Use the
  backend UI for those.
- Update flags are only available on frontends that implement them. Older
  installed frontends return a typed `CLIError` (unknown flag) or `APIError`
  (404) instead.

Other limitations:

- CLI mode is not a stable API: it parses the documented `bee-cli --json`
  payloads. Extra fields are ignored, but a frontend that removes documented
  fields can surface a typed parse error.
- The CLI has no workspace IDs, so `Workspace.ID` falls back to the workspace
  name. `Chat.WorkspaceID` in CLI mode is the workspace reference reported by
  the CLI (a name or path), falling back to the reference used by the call; it
  is not an API-style ID.
- API mode requires a running `bee-api` server; the default URL is loopback.
- `WithHTTPClient` lets applications supply proxies, TLS configuration and
  timeouts. Per-call deadlines should come from the context.

## Development

```console
$ gofmt -l .
$ go vet ./...
$ go test ./...
```

The test suite uses `httptest` servers for API mode and generated POSIX shell
executables for CLI mode. It covers both transports, parameter mapping, JSON and
NDJSON parsing, typed errors, context cancellation and update progress.

Package layout:

| File | Responsibility |
| --- | --- |
| `client.go` | public `Client`, options and backend selection |
| `transport.go` | internal transport interface |
| `cli.go` | `bee-cli` process transport and JSON/NDJSON parsing |
| `api.go` | HTTP `/v1` transport |
| `dto.go` | public data types and defaults |
| `errors.go` | `APIError` and `CLIError` |
| `jsonutil.go` | tolerant decoding helpers |

## License

Apache License 2.0. See [LICENSE](LICENSE).
