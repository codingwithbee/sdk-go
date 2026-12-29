package bee

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// cliTransport implements transport by invoking the bee-cli command line
// frontend with --json and parsing its JSON / NDJSON output.
type cliTransport struct {
	command string
}

// newCLITransport builds a CLI transport for command.
func newCLITransport(command string) *cliTransport {
	return &cliTransport{command: normalizeCommand(command)}
}

// commandResult captures a finished command invocation. exitCode is zero for a
// successful process; a start failure is reported as an error instead.
type commandResult struct {
	stdout   []byte
	stderr   []byte
	exitCode int
}

// Version runs `bee-cli --version` and parses the human-readable line.
func (t *cliTransport) Version(ctx context.Context) (VersionInfo, error) {
	result, err := t.run(ctx, "--version")
	if err != nil {
		return VersionInfo{}, err
	}
	if result.exitCode != 0 {
		return VersionInfo{}, t.cliError(result)
	}
	info, err := parseVersionOutput(result.stdout)
	if err != nil {
		return VersionInfo{}, &CLIError{
			Command:  t.command,
			ExitCode: result.exitCode,
			Message:  err.Error(),
			Stderr:   strings.TrimSpace(string(result.stderr)),
			Cause:    err,
		}
	}
	return info, nil
}

// parseVersionOutput accepts the documented plain text line and, tolerantly, a
// JSON object from a newer frontend.
func parseVersionOutput(output []byte) (VersionInfo, error) {
	text := strings.TrimSpace(string(output))
	if text == "" {
		return VersionInfo{}, fmt.Errorf("empty version output")
	}
	if strings.HasPrefix(text, "{") {
		payload, err := decodeObject(output)
		if err != nil {
			return VersionInfo{}, fmt.Errorf("invalid version JSON: %w", err)
		}
		return VersionInfo{
			Frontend:     FrontendCLI,
			Version:      str(payload, "version", "current_version"),
			AgentVersion: str(payload, "agent_version", "agent"),
			Backend:      BackendCLI,
		}, nil
	}
	versionLinePattern := regexp.MustCompile(`(?m)^\s*\S+\s+(\S+)\s+\(agent\s+([^)]*)\)\s*$`)
	versionOnlyPattern := regexp.MustCompile(`(?m)^\s*\S+\s+(\d+\.\d+\.\d+(?:[-+][^\s)]+)?)\s*$`)
	if matches := versionLinePattern.FindStringSubmatch(text); matches != nil {
		return VersionInfo{
			Frontend:     FrontendCLI,
			Version:      matches[1],
			AgentVersion: strings.TrimSpace(matches[2]),
			Backend:      BackendCLI,
		}, nil
	}
	if matches := versionOnlyPattern.FindStringSubmatch(text); matches != nil {
		return VersionInfo{
			Frontend: FrontendCLI,
			Version:  matches[1],
			Backend:  BackendCLI,
		}, nil
	}
	return VersionInfo{}, fmt.Errorf("could not parse version output %q", truncate(text, 200))
}

// ListTools runs `--list-tools --json`.
func (t *cliTransport) ListTools(ctx context.Context) ([]string, error) {
	payload, err := t.runJSON(ctx, "--list-tools")
	if err != nil {
		return nil, err
	}
	if tools := stringsAt(payload, "tools"); tools != nil {
		return tools, nil
	}
	if tools := stringsAt(payload, "items"); tools != nil {
		return tools, nil
	}
	return []string{}, nil
}

// ListWorkspaces runs `--list-workspaces --json`.
func (t *cliTransport) ListWorkspaces(ctx context.Context) ([]Workspace, error) {
	payload, err := t.runJSON(ctx, "--list-workspaces")
	if err != nil {
		return nil, err
	}
	entries := anyObjectsAt(payload, "workspaces")
	workspaces := make([]Workspace, 0, len(entries))
	for _, entry := range entries {
		workspaces = append(workspaces, workspaceFromMap(entry))
	}
	return workspaces, nil
}

// CreateWorkspace maps to the documented --create-workspace invocation.
func (t *cliTransport) CreateWorkspace(ctx context.Context, name string, directories []string) (Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Workspace{}, t.usageError("workspace name is required")
	}
	directories = compactStrings(directories)
	if len(directories) == 0 {
		return Workspace{}, t.usageError("at least one workspace directory is required")
	}
	args := []string{"--create-workspace", directories[0], "--name", name}
	for _, directory := range directories[1:] {
		args = append(args, "--directory", directory)
	}
	payload, err := t.runJSON(ctx, args...)
	if err != nil {
		return Workspace{}, err
	}
	if nested, ok := objectAt(payload, "workspace"); ok {
		payload = nested
	}
	workspace := workspaceFromMap(payload)
	if workspace.Name == "" {
		workspace.Name = name
	}
	if workspace.ID == "" {
		workspace.ID = workspace.Name
	}
	if len(workspace.Directories) == 0 {
		workspace.Directories = append([]string(nil), directories...)
	}
	return workspace, nil
}

// DeleteWorkspace runs `--delete-workspace <idOrName> --json`.
func (t *cliTransport) DeleteWorkspace(ctx context.Context, idOrName string) error {
	idOrName = strings.TrimSpace(idOrName)
	if idOrName == "" {
		return t.usageError("workspace id or name is required")
	}
	return t.runOK(ctx, "--delete-workspace", idOrName)
}

// ListChats runs `--list-chats --workspace <workspace> --json`.
func (t *cliTransport) ListChats(ctx context.Context, workspace string) ([]Chat, error) {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		return nil, t.usageError("workspace is required")
	}
	payload, err := t.runJSON(ctx, "--list-chats", "--workspace", workspace)
	if err != nil {
		return nil, err
	}
	fallback := str(payload, "workspace_id", "workspace", "path")
	if fallback == "" {
		fallback = workspace
	}
	entries := anyObjectsAt(payload, "chats")
	chats := make([]Chat, 0, len(entries))
	for _, entry := range entries {
		chats = append(chats, chatFromMap(entry, fallback))
	}
	return chats, nil
}

// CreateChat runs `--create-chat --workspace <workspace> --name <title> --json`.
func (t *cliTransport) CreateChat(ctx context.Context, workspace, title string) (Chat, error) {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		return Chat{}, t.usageError("workspace is required")
	}
	payload, err := t.runJSON(ctx, "--create-chat", "--workspace", workspace, "--name", title)
	if err != nil {
		return Chat{}, err
	}
	if nested, ok := objectAt(payload, "conversation"); ok {
		payload = nested
	}
	chat := chatFromMap(payload, workspace)
	// The CLI reports the workspace name or path in this response; keep it and
	// fall back to the reference the caller used.
	if workspaceID := str(payload, "workspace_id", "workspace"); workspaceID != "" {
		chat.WorkspaceID = workspaceID
	}
	if chat.WorkspaceID == "" {
		chat.WorkspaceID = workspace
	}
	if chat.Title == "" {
		chat.Title = title
	}
	return chat, nil
}

// GetChat runs `--show-chat <chatID> --json`.
func (t *cliTransport) GetChat(ctx context.Context, chatID string) (Chat, error) {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return Chat{}, t.usageError("chat id is required")
	}
	payload, err := t.runJSON(ctx, "--show-chat", chatID)
	if err != nil {
		return Chat{}, err
	}
	if nested, ok := objectAt(payload, "conversation"); ok {
		return chatFromMap(nested, str(nested, "project", "workspace_id")), nil
	}
	return chatFromMap(payload, str(payload, "workspace_id", "workspace")), nil
}

// DeleteChat runs `--delete-chat <chatID> --json`.
func (t *cliTransport) DeleteChat(ctx context.Context, chatID string) error {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return t.usageError("chat id is required")
	}
	return t.runOK(ctx, "--delete-chat", chatID)
}

// SendMessage runs the prompt to completion and folds the bee.stream NDJSON
// output into a MessageResult.
func (t *cliTransport) SendMessage(ctx context.Context, chatID, prompt string, options MessageOptions) (MessageResult, error) {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return MessageResult{}, t.usageError("chat id is required")
	}
	result, err := t.run(ctx, t.messageArgs(chatID, prompt, options)...)
	if err != nil {
		return MessageResult{}, err
	}
	message := MessageResult{ChatID: chatID}
	var streamMessage string
	var doneSeen bool
	var doneOK bool
	parseErr := forEachJSONLine(bytes.NewReader(result.stdout), func(event map[string]any) error {
		eventType := str(event, "type")
		if eventType == "error" {
			if streamMessage == "" {
				streamMessage = str(event, "message")
				if streamMessage == "" {
					streamMessage = "the CLI reported an error"
				}
			}
			return nil
		}
		if eventType == "" && event["updated"] == nil && event["text"] != nil {
			// Tolerate a single message response object.
			if id := str(event, "chat", "chat_id", "conversation"); id != "" {
				message.ChatID = id
			}
			message.Text = str(event, "text")
			return nil
		}
		message.Events = append(message.Events, StreamEvent{Type: eventType, Data: event})
		switch eventType {
		case "message_delta":
			message.Text += str(event, "text")
		case "done":
			doneSeen = true
			if id := str(event, "chat", "conversation"); id != "" {
				message.ChatID = id
			}
			if text := str(event, "text"); text != "" && message.Text == "" {
				message.Text = text
			}
			if ok, present := boolean(event, "ok"); present {
				doneOK = ok
			} else {
				doneOK = true
			}
			if !doneOK && streamMessage == "" {
				streamMessage = str(event, "error")
				if streamMessage == "" {
					streamMessage = "the run failed"
				}
			}
		}
		return nil
	})
	if parseErr != nil {
		return message, t.streamParseError(result, parseErr)
	}
	if streamMessage != "" {
		cliErr := t.cliError(result)
		cliErr.Message = streamMessage
		return message, cliErr
	}
	if result.exitCode != 0 {
		return message, t.cliError(result)
	}
	if doneSeen && !doneOK {
		return message, &CLIError{
			Command:  t.command,
			ExitCode: result.exitCode,
			Message:  "the run failed",
			Stderr:   strings.TrimSpace(string(result.stderr)),
		}
	}
	if message.ChatID == "" {
		message.ChatID = chatID
	}
	return message, nil
}

// StreamMessage invokes onEvent for each bee.stream line as the CLI emits it.
func (t *cliTransport) StreamMessage(ctx context.Context, chatID, prompt string, onEvent func(StreamEvent)) error {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return t.usageError("chat id is required")
	}
	command := exec.CommandContext(nonNilContext(ctx), t.command, t.messageArgs(chatID, prompt, MessageOptions{})...)
	var stderr bytes.Buffer
	stdout, err := command.StdoutPipe()
	if err != nil {
		return &CLIError{Command: t.command, ExitCode: -1, Message: fmt.Sprintf("could not open stdout: %v", err), Cause: err}
	}
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		return &CLIError{Command: t.command, ExitCode: -1, Message: err.Error(), Cause: err}
	}
	var streamMessage string
	scanErr := forEachJSONLine(stdout, func(event map[string]any) error {
		eventType := str(event, "type")
		if eventType == "error" {
			if streamMessage == "" {
				streamMessage = str(event, "message")
				if streamMessage == "" {
					streamMessage = "the CLI reported an error"
				}
			}
			return nil
		}
		if eventType == "done" {
			if ok, present := boolean(event, "ok"); present && !ok && streamMessage == "" {
				streamMessage = str(event, "error")
				if streamMessage == "" {
					streamMessage = "the run failed"
				}
			}
		}
		if onEvent != nil {
			onEvent(StreamEvent{Type: eventType, Data: event})
		}
		return nil
	})
	waitErr := command.Wait()
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	if streamMessage != "" {
		return &CLIError{
			Command:  t.command,
			ExitCode: exitCodeOf(waitErr),
			Message:  streamMessage,
			Stderr:   strings.TrimSpace(stderr.String()),
			Cause:    waitErr,
		}
	}
	if waitErr != nil {
		return &CLIError{
			Command:  t.command,
			ExitCode: exitCodeOf(waitErr),
			Message:  firstNonEmpty(strings.TrimSpace(stderr.String()), waitErr.Error()),
			Stderr:   strings.TrimSpace(stderr.String()),
			Cause:    waitErr,
		}
	}
	if scanErr != nil {
		return &CLIError{
			Command:  t.command,
			ExitCode: 0,
			Message:  fmt.Sprintf("invalid bee.stream output: %v", scanErr),
			Stderr:   strings.TrimSpace(stderr.String()),
			Cause:    scanErr,
		}
	}
	return nil
}

// ImportConversation writes the export to a temporary file and runs
// `--import-conversation <file> --chat <chatID> --conversation-format <format>`.
func (t *cliTransport) ImportConversation(ctx context.Context, chatID string, content []byte, format string) (ConversationImportResult, error) {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return ConversationImportResult{}, t.usageError("chat id is required")
	}
	format = strings.TrimSpace(format)
	if format == "" {
		format = "auto"
	}
	file, err := os.CreateTemp("", "bee-import-*")
	if err != nil {
		return ConversationImportResult{}, &CLIError{Command: t.command, ExitCode: -1, Message: err.Error(), Cause: err}
	}
	path := file.Name()
	defer os.Remove(path)
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		return ConversationImportResult{}, &CLIError{Command: t.command, ExitCode: -1, Message: err.Error(), Cause: err}
	}
	if err := file.Close(); err != nil {
		return ConversationImportResult{}, &CLIError{Command: t.command, ExitCode: -1, Message: err.Error(), Cause: err}
	}
	payload, err := t.runJSON(ctx, "--import-conversation", path, "--chat", chatID, "--conversation-format", format)
	if err != nil {
		return ConversationImportResult{}, err
	}
	result := importResultFromMap(payload)
	if result.ChatID == "" {
		result.ChatID = chatID
	}
	return result, nil
}

// Usage runs `--usage --json`.
func (t *cliTransport) Usage(ctx context.Context) (UsageSummary, error) {
	payload, err := t.runJSON(ctx, "--usage")
	if err != nil {
		return UsageSummary{}, err
	}
	return usageFromMap(payload), nil
}

// SetCompactionModel runs `--set-compaction-model provider:model --json`.
func (t *cliTransport) SetCompactionModel(ctx context.Context, provider, model string) (CompactionModel, error) {
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	if provider == "" || model == "" {
		return CompactionModel{}, t.usageError("compaction provider and model are required")
	}
	payload, err := t.runJSON(ctx, "--set-compaction-model", provider+":"+model)
	if err != nil {
		return CompactionModel{}, err
	}
	result := compactionModelFromMap(payload)
	if result.Provider == "" {
		result.Provider = provider
	}
	if result.Model == "" {
		result.Model = model
	}
	return result, nil
}

// ResetCompactionModel runs `--reset-compaction-model --json`.
func (t *cliTransport) ResetCompactionModel(ctx context.Context) (CompactionModel, error) {
	payload, err := t.runJSON(ctx, "--reset-compaction-model")
	if err != nil {
		return CompactionModel{}, err
	}
	return compactionModelFromMap(payload), nil
}

// ListPrompts runs `--list-prompts --json` and parses the prompt summaries.
func (t *cliTransport) ListPrompts(ctx context.Context) ([]PromptSummary, error) {
	payload, err := t.runJSON(ctx, "--list-prompts")
	if err != nil {
		return nil, err
	}
	entries := anyObjectsAt(payload, "prompts")
	prompts := make([]PromptSummary, 0, len(entries))
	for _, entry := range entries {
		prompts = append(prompts, promptSummaryFromMap(entry))
	}
	return prompts, nil
}

// GetPrompt runs `--get-prompt <key> --json`.
func (t *cliTransport) GetPrompt(ctx context.Context, key string) (Prompt, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Prompt{}, t.usageError("prompt key is required")
	}
	payload, err := t.runJSON(ctx, "--get-prompt", key)
	if err != nil {
		return Prompt{}, err
	}
	prompt := promptFromMap(payload)
	if prompt.Key == "" {
		prompt.Key = key
	}
	return prompt, nil
}

// CreatePrompt runs `--create-prompt <key> --prompt-text <prompt>` with an
// optional `--prompt-label <label>`.
func (t *cliTransport) CreatePrompt(ctx context.Context, key, prompt, label string) (Prompt, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Prompt{}, t.usageError("prompt key is required")
	}
	args := []string{"--create-prompt", key, "--prompt-text", prompt}
	if label != "" {
		args = append(args, "--prompt-label", label)
	}
	payload, err := t.runJSON(ctx, args...)
	if err != nil {
		return Prompt{}, err
	}
	created := promptFromMap(payload)
	if created.Key == "" {
		created.Key = key
	}
	return created, nil
}

// UpdatePrompt runs `--update-prompt <key> --prompt-text <prompt>` with an
// optional `--prompt-label <label>`.
func (t *cliTransport) UpdatePrompt(ctx context.Context, key, prompt, label string) (Prompt, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Prompt{}, t.usageError("prompt key is required")
	}
	args := []string{"--update-prompt", key, "--prompt-text", prompt}
	if label != "" {
		args = append(args, "--prompt-label", label)
	}
	payload, err := t.runJSON(ctx, args...)
	if err != nil {
		return Prompt{}, err
	}
	updated := promptFromMap(payload)
	if updated.Key == "" {
		updated.Key = key
	}
	return updated, nil
}

// DeletePrompt runs `--delete-prompt <key> --json`.
func (t *cliTransport) DeletePrompt(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return t.usageError("prompt key is required")
	}
	return t.runOK(ctx, "--delete-prompt", key)
}

// CheckUpdate runs `--check-update --json`.
func (t *cliTransport) CheckUpdate(ctx context.Context) (UpdateInfo, error) {
	payload, err := t.runJSON(ctx, "--check-update")
	if err != nil {
		return UpdateInfo{}, err
	}
	if nested, ok := objectAt(payload, "update"); ok {
		payload = nested
	}
	frontend := str(payload, "frontend")
	if frontend == "" {
		frontend = FrontendCLI
	}
	info := UpdateInfo{
		Frontend:            frontend,
		CurrentVersion:      str(payload, "current_version", "current"),
		LatestVersion:       str(payload, "latest_version", "latest"),
		CurrentAgentVersion: str(payload, "current_agent_version", "current_agent"),
		LatestAgentVersion:  str(payload, "latest_agent_version", "latest_agent"),
		DownloadURL:         str(payload, "download_url", "url"),
	}
	info.Available = updateAvailability(payload, info)
	return info, nil
}

// Update runs `--update --json`, forwarding update_progress events live and
// returning the terminal update event.
func (t *cliTransport) Update(ctx context.Context, onProgress func(UpdateProgress)) (UpdateResult, error) {
	command := exec.CommandContext(nonNilContext(ctx), t.command, "--update", "--json")
	var stderr bytes.Buffer
	stdout, err := command.StdoutPipe()
	if err != nil {
		return UpdateResult{}, &CLIError{Command: t.command, ExitCode: -1, Message: fmt.Sprintf("could not open stdout: %v", err), Cause: err}
	}
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		return UpdateResult{}, &CLIError{Command: t.command, ExitCode: -1, Message: err.Error(), Cause: err}
	}

	var update UpdateResult
	found := false
	var streamMessage string
	scanErr := forEachJSONLine(stdout, func(event map[string]any) error {
		eventType := str(event, "type")
		if eventType == "error" {
			if streamMessage == "" {
				streamMessage = str(event, "message")
				if streamMessage == "" {
					streamMessage = "the CLI reported an error"
				}
			}
			return nil
		}
		if phase := str(event, "phase"); phase != "" {
			progress := UpdateProgress{Phase: phase}
			progress.Received, _ = integer(event, "received", "downloaded")
			progress.Total, _ = integer(event, "total", "total_bytes")
			if onProgress != nil {
				onProgress(progress)
			}
			return nil
		}
		if eventType == "update" || event["updated"] != nil {
			update.Updated, _ = boolean(event, "updated")
			update.RestartRequired, _ = boolean(event, "restart_required")
			update.Version = str(event, "version")
			update.Message = str(event, "message")
			found = true
		}
		return nil
	})
	waitErr := command.Wait()
	if ctx != nil && ctx.Err() != nil {
		return update, ctx.Err()
	}
	if streamMessage != "" {
		return update, &CLIError{
			Command:  t.command,
			ExitCode: exitCodeOf(waitErr),
			Message:  streamMessage,
			Stderr:   strings.TrimSpace(stderr.String()),
			Cause:    waitErr,
		}
	}
	if waitErr != nil {
		return update, &CLIError{
			Command:  t.command,
			ExitCode: exitCodeOf(waitErr),
			Message:  firstNonEmpty(strings.TrimSpace(stderr.String()), waitErr.Error()),
			Stderr:   strings.TrimSpace(stderr.String()),
			Cause:    waitErr,
		}
	}
	if scanErr != nil {
		return update, &CLIError{
			Command:  t.command,
			ExitCode: 0,
			Message:  fmt.Sprintf("invalid update output: %v", scanErr),
			Stderr:   strings.TrimSpace(stderr.String()),
			Cause:    scanErr,
		}
	}
	if !found {
		return update, &CLIError{
			Command:  t.command,
			ExitCode: 0,
			Message:  "update did not report a result",
			Stderr:   strings.TrimSpace(stderr.String()),
		}
	}
	return update, nil
}

// messageArgs builds the shared send/stream invocation.
func (t *cliTransport) messageArgs(chatID, prompt string, options MessageOptions) []string {
	args := []string{"--prompt", prompt, "--chat", chatID}
	if options.Provider != "" {
		args = append(args, "--provider", options.Provider)
	}
	if options.Model != "" {
		args = append(args, "--model", options.Model)
	}
	if options.Yes {
		args = append(args, "--yes")
	}
	for _, image := range options.Images {
		args = append(args, "--image", image)
	}
	return append(args, "--json")
}

// run executes the command and captures its output. A non-zero process exit is
// returned in commandResult, not as an error, so callers can parse error events.
func (t *cliTransport) run(ctx context.Context, args ...string) (commandResult, error) {
	command := exec.CommandContext(nonNilContext(ctx), t.command, args...)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	result := commandResult{stdout: stdout.Bytes(), stderr: stderr.Bytes()}
	if ctx != nil && ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.exitCode = exitErr.ExitCode()
			return result, nil
		}
		result.exitCode = -1
		return result, &CLIError{
			Command:  t.command,
			ExitCode: -1,
			Message:  err.Error(),
			Stderr:   strings.TrimSpace(stderr.String()),
			Cause:    err,
		}
	}
	return result, nil
}

// runJSON executes a command with --json and decodes its single JSON object.
func (t *cliTransport) runJSON(ctx context.Context, args ...string) (map[string]any, error) {
	full := make([]string, 0, len(args)+1)
	full = append(full, args...)
	full = append(full, "--json")
	result, err := t.run(ctx, full...)
	if err != nil {
		return nil, err
	}
	if result.exitCode != 0 {
		return nil, t.cliError(result)
	}
	payload, err := decodeObject(result.stdout)
	if err != nil {
		return nil, &CLIError{
			Command:  t.command,
			ExitCode: result.exitCode,
			Message:  fmt.Sprintf("invalid JSON output: %v", err),
			Stderr:   strings.TrimSpace(string(result.stderr)),
			Cause:    err,
		}
	}
	if str(payload, "type") == "error" {
		return nil, &CLIError{
			Command:  t.command,
			ExitCode: result.exitCode,
			Message:  firstNonEmpty(str(payload, "message"), "the CLI reported an error"),
			Stderr:   strings.TrimSpace(string(result.stderr)),
		}
	}
	return payload, nil
}

// runOK executes a command and only checks the exit status.
func (t *cliTransport) runOK(ctx context.Context, args ...string) error {
	result, err := t.run(ctx, append(append([]string(nil), args...), "--json")...)
	if err != nil {
		return err
	}
	if result.exitCode != 0 {
		return t.cliError(result)
	}
	if payload, decodeErr := decodeObject(result.stdout); decodeErr == nil && str(payload, "type") == "error" {
		return &CLIError{
			Command:  t.command,
			ExitCode: result.exitCode,
			Message:  firstNonEmpty(str(payload, "message"), "the CLI reported an error"),
			Stderr:   strings.TrimSpace(string(result.stderr)),
		}
	}
	return nil
}

// cliError builds a typed error from a failed command, preferring an explicit
// error event on stdout over stderr.
func (t *cliTransport) cliError(result commandResult) *CLIError {
	message := ""
	for _, line := range reverseLines(result.stdout) {
		event, err := decodeObject([]byte(line))
		if err != nil {
			continue
		}
		if str(event, "type") == "error" {
			message = str(event, "message")
			if message == "" {
				message = "the CLI reported an error"
			}
			break
		}
	}
	stderr := strings.TrimSpace(string(result.stderr))
	if message == "" {
		message = stderr
	}
	if message == "" {
		message = fmt.Sprintf("%s exited with code %d", t.command, result.exitCode)
	}
	return &CLIError{
		Command:  t.command,
		ExitCode: result.exitCode,
		Message:  message,
		Stderr:   stderr,
	}
}

// streamParseError converts a malformed NDJSON line into a typed error.
func (t *cliTransport) streamParseError(result commandResult, err error) *CLIError {
	return &CLIError{
		Command:  t.command,
		ExitCode: result.exitCode,
		Message:  fmt.Sprintf("invalid bee.stream output: %v", err),
		Stderr:   strings.TrimSpace(string(result.stderr)),
		Cause:    err,
	}
}

// usageError reports invalid SDK-side arguments before starting a process.
func (t *cliTransport) usageError(message string) *CLIError {
	return &CLIError{Command: t.command, ExitCode: -1, Message: message}
}

// workspaceFromMap normalizes a workspace object from either backend. The CLI
// has no workspace ids, so the name is used as the id there.
func workspaceFromMap(entry map[string]any) Workspace {
	name := str(entry, "name", "title")
	id := str(entry, "id", "workspace_id")
	if id == "" {
		id = name
	}
	if name == "" {
		name = id
	}
	directories := stringsAt(entry, "directories")
	if directories == nil {
		if path := str(entry, "path"); path != "" {
			directories = []string{path}
		}
	}
	if directories == nil {
		directories = []string{}
	}
	return Workspace{ID: id, Name: name, Directories: directories}
}

// chatFromMap normalizes a chat object and uses fallbackWorkspace when the
// payload does not carry a workspace reference.
func chatFromMap(entry map[string]any, fallbackWorkspace string) Chat {
	if nested, ok := objectAt(entry, "conversation"); ok {
		if str(entry, "id", "title") == "" {
			entry = nested
		}
	}
	id := str(entry, "id", "chat_id", "conversation_id")
	title := str(entry, "title", "name")
	workspace := str(entry, "workspace_id", "workspace", "project")
	if workspace == "" {
		workspace = fallbackWorkspace
	}
	return Chat{ID: id, WorkspaceID: workspace, Title: title}
}

// compactStrings trims values and drops empty entries.
func compactStrings(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}

// reverseLines splits non-empty lines in reverse order for error extraction.
func reverseLines(output []byte) []string {
	lines := strings.Split(string(output), "\n")
	for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
		lines[i], lines[j] = lines[j], lines[i]
	}
	return lines
}

// exitCodeOf extracts a process exit code from a wait error.
func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

// firstNonEmpty returns the first non-empty string.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
