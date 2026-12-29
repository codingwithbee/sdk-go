package bee

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCLIVersionText(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--version" ]; then echo "bee-cli 0.5.0 (agent 0.2.0)"; fi`)
	client := NewClient(WithCLI(command))

	info, err := client.Version(context.Background())
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	want := VersionInfo{Frontend: FrontendCLI, Version: "0.5.0", AgentVersion: "0.2.0", Backend: BackendCLI}
	if info != want {
		t.Fatalf("Version = %+v, want %+v", info, want)
	}
	requireArgs(t, logPath, "--version")
}

func TestCLIVersionJSONTolerance(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--version" ]; then echo '{"version":"1.2.3","agent_version":"9.9.9"}'; fi`)
	client := NewClient(WithCLI(command))

	info, err := client.Version(context.Background())
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if info.Version != "1.2.3" || info.AgentVersion != "9.9.9" {
		t.Fatalf("Version = %+v", info)
	}
}

func TestCLIListTools(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--list-tools" ]; then echo '{"type":"tools","tools":["bash","read"]}'; fi`)
	client := NewClient(WithCLI(command))

	tools, err := client.ListTools(context.Background())
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if strings.Join(tools, ",") != "bash,read" {
		t.Fatalf("tools = %v", tools)
	}
	requireArgs(t, logPath, "--list-tools", "--json")
}

func TestCLIListToolsBareArray(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--list-tools" ]; then echo '["read","write"]'; fi`)
	client := NewClient(WithCLI(command))

	tools, err := client.ListTools(context.Background())
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if strings.Join(tools, ",") != "read,write" {
		t.Fatalf("tools = %v", tools)
	}
}

func TestCLIListWorkspaces(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--list-workspaces" ]; then
cat <<'EOF'
{"type":"workspaces","workspaces":[{"name":"Demo","path":"/work/demo","directories":["/work/demo","/work/shared"],"icon":"folder"}]}
EOF
fi`)
	client := NewClient(WithCLI(command))

	workspaces, err := client.ListWorkspaces(context.Background())
	if err != nil {
		t.Fatalf("ListWorkspaces: %v", err)
	}
	if len(workspaces) != 1 {
		t.Fatalf("workspaces = %+v", workspaces)
	}
	workspace := workspaces[0]
	if workspace.ID != "Demo" || workspace.Name != "Demo" {
		t.Fatalf("workspace = %+v, want CLI name as id", workspace)
	}
	if strings.Join(workspace.Directories, ",") != "/work/demo,/work/shared" {
		t.Fatalf("directories = %v", workspace.Directories)
	}
	requireArgs(t, logPath, "--list-workspaces", "--json")
}

func TestCLICreateWorkspaceParameterMapping(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--create-workspace" ]; then
echo '{"type":"workspace_created","path":"/work/a","name":"Demo","directories":["/work/a","/work/b"],"icon":"folder"}'
fi`)
	client := NewClient(WithCLI(command))

	workspace, err := client.CreateWorkspace(context.Background(), "Demo", []string{"/work/a", "/work/b"})
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if workspace.Name != "Demo" || workspace.ID != "Demo" {
		t.Fatalf("workspace = %+v", workspace)
	}
	requireArgs(t, logPath, "--create-workspace", "/work/a", "--name", "Demo", "--directory", "/work/b", "--json")
}

func TestCLICreateWorkspaceRequiresDirectory(t *testing.T) {
	command, logPath := newFakeCLI(t, `echo '{"type":"workspace_created"}'`)
	client := NewClient(WithCLI(command))

	_, err := client.CreateWorkspace(context.Background(), "Demo", nil)
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if cliErr.ExitCode != -1 || !strings.Contains(cliErr.Message, "directory") {
		t.Fatalf("CLIError = %+v", cliErr)
	}
	if len(readArgs(t, logPath)) != 0 {
		t.Fatal("CLI should not run when validation fails")
	}
}

func TestCLIDeleteWorkspace(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--delete-workspace" ]; then echo '{"type":"workspace_deleted","name":"Demo"}'; fi`)
	client := NewClient(WithCLI(command))

	if err := client.DeleteWorkspace(context.Background(), "Demo"); err != nil {
		t.Fatalf("DeleteWorkspace: %v", err)
	}
	requireArgs(t, logPath, "--delete-workspace", "Demo", "--json")
}

func TestCLIListChats(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--list-chats" ]; then
echo '{"type":"chats","workspace":"Demo","path":"/work/demo","chats":[{"id":"c1","title":"First","updated_at":"2026-01-01T00:00:00Z"}]}'
fi`)
	client := NewClient(WithCLI(command))

	chats, err := client.ListChats(context.Background(), "Demo")
	if err != nil {
		t.Fatalf("ListChats: %v", err)
	}
	if len(chats) != 1 {
		t.Fatalf("chats = %+v", chats)
	}
	if chats[0] != (Chat{ID: "c1", WorkspaceID: "Demo", Title: "First"}) {
		t.Fatalf("chat = %+v", chats[0])
	}
	requireArgs(t, logPath, "--list-chats", "--workspace", "Demo", "--json")
}

func TestCLICreateChat(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--create-chat" ]; then
echo '{"type":"chat_created","id":"c1","workspace":"/work/demo","title":"Planning"}'
fi`)
	client := NewClient(WithCLI(command))

	chat, err := client.CreateChat(context.Background(), "Demo", "Planning")
	if err != nil {
		t.Fatalf("CreateChat: %v", err)
	}
	if chat.ID != "c1" || chat.Title != "Planning" || chat.WorkspaceID != "/work/demo" {
		t.Fatalf("chat = %+v", chat)
	}
	requireArgs(t, logPath, "--create-chat", "--workspace", "Demo", "--name", "Planning", "--json")
}

func TestCLIGetChat(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--show-chat" ]; then
echo '{"type":"chat","conversation":{"id":"c1","project":"/work/demo","title":"History"},"messages":[],"stats":{},"errors":[]}'
fi`)
	client := NewClient(WithCLI(command))

	chat, err := client.GetChat(context.Background(), "c1")
	if err != nil {
		t.Fatalf("GetChat: %v", err)
	}
	if chat != (Chat{ID: "c1", WorkspaceID: "/work/demo", Title: "History"}) {
		t.Fatalf("chat = %+v", chat)
	}
	requireArgs(t, logPath, "--show-chat", "c1", "--json")
}

func TestCLIDeleteChat(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--delete-chat" ]; then echo '{"type":"chat_deleted","id":"c1"}'; fi`)
	client := NewClient(WithCLI(command))

	if err := client.DeleteChat(context.Background(), "c1"); err != nil {
		t.Fatalf("DeleteChat: %v", err)
	}
	requireArgs(t, logPath, "--delete-chat", "c1", "--json")
}

func TestCLISendMessageParameterMappingAndParsing(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--prompt" ]; then
cat <<'EOF'
{"protocol":"bee.stream","version":1,"type":"message_delta","conversation":"c1","text":"Hel"}
{"protocol":"bee.stream","version":1,"type":"tool_start","conversation":"c1","tool":{"name":"read"}}
{"protocol":"bee.stream","version":1,"type":"message_delta","conversation":"c1","text":"lo"}
{"protocol":"bee.stream","version":1,"type":"done","conversation":"c1","ok":true,"cancelled":false}
EOF
fi`)
	client := NewClient(WithCLI(command))

	result, err := client.SendMessage(context.Background(), "c1", "Hi", MessageOptions{
		Provider: "fake",
		Model:    "model-1",
		Yes:      true,
		Images:   []string{"a.png", "b.png"},
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if result.ChatID != "c1" || result.Text != "Hello" {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Events) != 4 {
		t.Fatalf("events = %d, want 4", len(result.Events))
	}
	if result.Events[1].Type != "tool_start" {
		t.Fatalf("event[1] = %+v", result.Events[1])
	}
	if tool, ok := result.Events[1].Data["tool"].(map[string]any); !ok || tool["name"] != "read" {
		t.Fatalf("tool payload = %#v", result.Events[1].Data["tool"])
	}
	requireArgs(t, logPath, "--prompt", "Hi", "--chat", "c1", "--provider", "fake", "--model", "model-1", "--yes", "--image", "a.png", "--image", "b.png", "--json")
}

func TestCLISendMessageErrorEvent(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--prompt" ]; then
echo '{"type":"error","message":"provider exploded"}'
exit 1
fi`)
	client := NewClient(WithCLI(command))

	_, err := client.SendMessage(context.Background(), "c1", "Hi", MessageOptions{})
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if cliErr.ExitCode != 1 || cliErr.Message != "provider exploded" {
		t.Fatalf("CLIError = %+v", cliErr)
	}
}

func TestCLISendMessageDoneNotOK(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--prompt" ]; then
echo '{"type":"done","conversation":"c1","ok":false,"error":"cancelled by user"}'
fi`)
	client := NewClient(WithCLI(command))

	_, err := client.SendMessage(context.Background(), "c1", "Hi", MessageOptions{})
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if cliErr.Message != "cancelled by user" {
		t.Fatalf("CLIError = %+v", cliErr)
	}
}

func TestCLIStreamMessage(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--prompt" ]; then
printf '%s\n' '{"type":"message_delta","text":"A"}'
printf '%s\n' '{"type":"message_delta","text":"B"}'
printf '%s\n' '{"type":"done","ok":true}'
fi`)
	client := NewClient(WithCLI(command))

	var events []StreamEvent
	err := client.StreamMessage(context.Background(), "c1", "Hi", func(event StreamEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatalf("StreamMessage: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("events = %d, want 3", len(events))
	}
	if events[0].Type != "message_delta" || events[0].Data["text"] != "A" {
		t.Fatalf("event[0] = %+v", events[0])
	}
	if events[2].Type != "done" {
		t.Fatalf("event[2] = %+v", events[2])
	}
}

func TestCLIStreamMessageError(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--prompt" ]; then
echo '{"type":"message_delta","text":"partial"}'
echo '{"type":"error","message":"stream broke"}'
exit 2
fi`)
	client := NewClient(WithCLI(command))

	var events []StreamEvent
	err := client.StreamMessage(context.Background(), "c1", "Hi", func(event StreamEvent) {
		events = append(events, event)
	})
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if cliErr.ExitCode != 2 || cliErr.Message != "stream broke" {
		t.Fatalf("CLIError = %+v", cliErr)
	}
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
}

func TestCLIStreamMessageNilCallback(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--prompt" ]; then echo '{"type":"done","ok":true}'; fi`)
	client := NewClient(WithCLI(command))
	if err := client.StreamMessage(context.Background(), "c1", "Hi", nil); err != nil {
		t.Fatalf("StreamMessage: %v", err)
	}
}

func TestCLIMalformedJSON(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--list-tools" ]; then echo 'not json'; fi`)
	client := NewClient(WithCLI(command))

	_, err := client.ListTools(context.Background())
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if !strings.Contains(cliErr.Message, "invalid JSON") {
		t.Fatalf("CLIError = %+v", cliErr)
	}
}

func TestCLINonZeroExitWithoutErrorEvent(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--list-workspaces" ]; then echo "database locked" >&2; exit 3; fi`)
	client := NewClient(WithCLI(command))

	_, err := client.ListWorkspaces(context.Background())
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if cliErr.ExitCode != 3 || cliErr.Message != "database locked" {
		t.Fatalf("CLIError = %+v", cliErr)
	}
}

func TestCLICommandNotFound(t *testing.T) {
	client := NewClient(WithCLI(filepath.Join(t.TempDir(), "missing-bee")))
	_, err := client.Version(context.Background())
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if cliErr.ExitCode != -1 || !strings.Contains(cliErr.Message, "missing-bee") {
		t.Fatalf("CLIError = %+v", cliErr)
	}
}

func TestCLIContextCancellation(t *testing.T) {
	command, _ := newFakeCLI(t, `exec sleep 5`)
	client := NewClient(WithCLI(command))
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	_, err := client.ListTools(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
}

func TestCLIUpdate(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--check-update" ]; then
echo '{"type":"update_check","available":true,"frontend":"bee-cli","current_version":"0.5.0","latest_version":"0.6.0","current_agent_version":"0.2.0","latest_agent_version":"0.3.0","download_url":"https://example.test/bee-cli"}'
fi
if [ "$1" = "--update" ]; then
echo '{"type":"update_progress","phase":"downloading","received":10,"total":100}'
echo '{"type":"update_progress","phase":"installing","received":100}'
echo '{"type":"update","updated":true,"restart_required":true,"version":"0.6.0","message":"done"}'
fi`)
	client := NewClient(WithCLI(command))

	info, err := client.CheckUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckUpdate: %v", err)
	}
	if !info.Available || info.Frontend != FrontendCLI || info.LatestVersion != "0.6.0" || info.LatestAgentVersion != "0.3.0" {
		t.Fatalf("UpdateInfo = %+v", info)
	}
	if info.DownloadURL != "https://example.test/bee-cli" {
		t.Fatalf("DownloadURL = %q", info.DownloadURL)
	}
	requireArgs(t, logPath, "--check-update", "--json")

	var progress []UpdateProgress
	result, err := client.Update(context.Background(), func(item UpdateProgress) {
		progress = append(progress, item)
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !result.Updated || !result.RestartRequired || result.Version != "0.6.0" || result.Message != "done" {
		t.Fatalf("UpdateResult = %+v", result)
	}
	if len(progress) != 2 {
		t.Fatalf("progress = %+v", progress)
	}
	if progress[0].Phase != "downloading" || progress[0].Received != 10 || progress[0].Total != 100 {
		t.Fatalf("progress[0] = %+v", progress[0])
	}
	if progress[1].Phase != "installing" || progress[1].Total != 0 {
		t.Fatalf("progress[1] = %+v", progress[1])
	}
	requireArgs(t, logPath, "--update", "--json")
}

func TestCLICheckUpdateComputesAvailability(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--check-update" ]; then
echo '{"type":"update_check","current_version":"0.5.0","latest_version":"0.5.0","current_agent_version":"0.2.0","latest_agent_version":"0.2.0"}'
fi`)
	client := NewClient(WithCLI(command))

	info, err := client.CheckUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckUpdate: %v", err)
	}
	if info.Available {
		t.Fatalf("available = true, want false for equal versions")
	}
	if info.Frontend != FrontendCLI {
		t.Fatalf("frontend = %q", info.Frontend)
	}
}

func TestCLIUpdateWithoutResult(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--update" ]; then echo '{"type":"update_progress","phase":"downloading","received":1}'; fi`)
	client := NewClient(WithCLI(command))

	_, err := client.Update(context.Background(), nil)
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if !strings.Contains(cliErr.Message, "did not report") {
		t.Fatalf("CLIError = %+v", cliErr)
	}
}

func TestCLIExecutableIsScript(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--list-tools" ]; then echo '{"tools":[]}'; fi`)
	if info, err := os.Stat(command); err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("fake CLI is not executable: %v", err)
	}
	if _, err := exec.LookPath(command); err != nil {
		t.Fatalf("fake CLI not runnable: %v", err)
	}
}

func TestCLIStreamMessageDoneNotOK(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--prompt" ]; then echo '{"type":"done","ok":false,"error":"tool rejected"}'; fi`)
	client := NewClient(WithCLI(command))

	err := client.StreamMessage(context.Background(), "c1", "Hi", func(event StreamEvent) {})
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if cliErr.Message != "tool rejected" {
		t.Fatalf("CLIError = %+v", cliErr)
	}
}

func TestCLIInvalidVersionOutput(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--version" ]; then echo "not a version"; fi`)
	client := NewClient(WithCLI(command))

	_, err := client.Version(context.Background())
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if !strings.Contains(cliErr.Message, "could not parse version") {
		t.Fatalf("CLIError = %+v", cliErr)
	}
}

func TestCLICheckUpdateCorrectsFalseAvailability(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--check-update" ]; then
echo '{"type":"update_check","available":false,"current_version":"0.5.0","latest_version":"0.6.0","current_agent_version":"0.2.0","latest_agent_version":"0.2.0"}'
fi`)
	client := NewClient(WithCLI(command))

	info, err := client.CheckUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckUpdate: %v", err)
	}
	if !info.Available {
		t.Fatal("availability should be corrected when the latest version differs")
	}
}

func TestCLIUsageParsesSummary(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--usage" ]; then
cat <<'JSON'
{"type":"usage","tokens":150,"cost":0.01,"input_tokens":100,"output_tokens":50,"cached_input_tokens":2,"models":["fake/fake-model"],"days":[{"date":"2026-12-18","tokens":150,"cost":0.01,"input_tokens":100,"output_tokens":50,"cached_input_tokens":2,"models":{"fake/fake-model":{"tokens":150,"cost":0.01,"input_tokens":100,"output_tokens":50,"cached_input_tokens":2}}}]}
JSON
fi`)
	client := NewClient(WithCLI(command))
	usage, err := client.Usage(context.Background())
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if usage.Tokens != 150 || usage.InputTokens != 100 || usage.OutputTokens != 50 || usage.CachedInputTokens != 2 {
		t.Fatalf("usage = %+v", usage)
	}
	if len(usage.Days) != 1 || usage.Days[0].Models["fake/fake-model"].InputTokens != 100 {
		t.Fatalf("days = %+v", usage.Days)
	}
	requireArgs(t, logPath, "--usage", "--json")
}

func TestCLIImportConversationUsesTempFile(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--import-conversation" ]; then
echo '{"type":"conversation_imported","chat_id":"c1","format":"generic","imported":2,"skipped":0}'
fi`)
	client := NewClient(WithCLI(command))
	result, err := client.ImportConversation(context.Background(), "c1", []byte("{}"), "generic")
	if err != nil {
		t.Fatalf("ImportConversation: %v", err)
	}
	if result.ChatID != "c1" || result.Imported != 2 || result.Format != "generic" {
		t.Fatalf("result = %+v", result)
	}
	args := strings.Split(readArgs(t, logPath)[0], " ")
	if args[0] != "--import-conversation" || args[2] != "--chat" || args[3] != "c1" {
		t.Fatalf("args = %v", args)
	}
	if _, err := os.Stat(args[1]); !os.IsNotExist(err) {
		t.Fatalf("temporary import file still exists: %s", args[1])
	}
}

func TestCLICompactionModelSetAndReset(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--set-compaction-model" ]; then
echo '{"type":"compaction_model_updated","provider":"deepseek","model":"deepseek-flash"}'
fi
if [ "$1" = "--reset-compaction-model" ]; then
echo '{"type":"compaction_model_reset","provider":"","model":""}'
fi`)
	client := NewClient(WithCLI(command))
	model, err := client.SetCompactionModel(context.Background(), "deepseek", "deepseek-flash")
	if err != nil || model.Provider != "deepseek" || model.Model != "deepseek-flash" {
		t.Fatalf("SetCompactionModel = %+v, %v", model, err)
	}
	requireArgs(t, logPath, "--set-compaction-model", "deepseek:deepseek-flash", "--json")
	reset, err := client.ResetCompactionModel(context.Background())
	if err != nil || reset.Provider != "" || reset.Model != "" {
		t.Fatalf("ResetCompactionModel = %+v, %v", reset, err)
	}
	requireArgs(t, logPath, "--reset-compaction-model", "--json")
}

func TestCLIListPrompts(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--list-prompts" ]; then
cat <<'JSON'
{"type":"prompts","prompts":[{"key":"system","label":"System","is_protected":true,"builtin":true,"updated_at":"2026-12-18T10:00:00Z"},{"key":"custom","label":"Custom","is_protected":false,"builtin":false,"updated_at":"2026-12-19T11:30:00Z"}]}
JSON
fi`)
	client := NewClient(WithCLI(command))

	prompts, err := client.ListPrompts(context.Background())
	if err != nil {
		t.Fatalf("ListPrompts: %v", err)
	}
	if len(prompts) != 2 {
		t.Fatalf("prompts = %+v", prompts)
	}
	want := PromptSummary{
		Key:         "system",
		Label:       "System",
		IsProtected: true,
		Builtin:     true,
		UpdatedAt:   "2026-12-18T10:00:00Z",
	}
	if prompts[0] != want {
		t.Fatalf("prompts[0] = %+v, want %+v", prompts[0], want)
	}
	if prompts[1].Key != "custom" || prompts[1].IsProtected || prompts[1].Builtin {
		t.Fatalf("prompts[1] = %+v", prompts[1])
	}
	requireArgs(t, logPath, "--list-prompts", "--json")
}

func TestCLIGetPrompt(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--get-prompt" ]; then
echo '{"type":"prompt","key":"custom","label":"Custom","prompt":"Be helpful.","is_protected":false,"builtin":false,"updated_at":"2026-12-19T11:30:00Z"}'
fi`)
	client := NewClient(WithCLI(command))

	prompt, err := client.GetPrompt(context.Background(), "custom")
	if err != nil {
		t.Fatalf("GetPrompt: %v", err)
	}
	want := Prompt{
		Key:         "custom",
		Label:       "Custom",
		Prompt:      "Be helpful.",
		IsProtected: false,
		Builtin:     false,
		UpdatedAt:   "2026-12-19T11:30:00Z",
	}
	if prompt != want {
		t.Fatalf("prompt = %+v, want %+v", prompt, want)
	}
	requireArgs(t, logPath, "--get-prompt", "custom", "--json")
}

func TestCLICreatePromptArgsAndParsing(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--create-prompt" ]; then
echo '{"type":"prompt","key":"custom","label":"Custom","prompt":"Be helpful.","is_protected":false,"builtin":false,"updated_at":"2026-12-19T11:30:00Z"}'
fi`)
	client := NewClient(WithCLI(command))

	prompt, err := client.CreatePrompt(context.Background(), "custom", "Be helpful.", "Custom")
	if err != nil {
		t.Fatalf("CreatePrompt: %v", err)
	}
	if prompt.Key != "custom" || prompt.Label != "Custom" || prompt.Prompt != "Be helpful." {
		t.Fatalf("prompt = %+v", prompt)
	}
	requireArgs(t, logPath, "--create-prompt", "custom", "--prompt-text", "Be helpful.", "--prompt-label", "Custom", "--json")
}

func TestCLICreatePromptOmitsEmptyLabel(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--create-prompt" ]; then
echo '{"type":"prompt","key":"custom","label":"","prompt":"Be helpful.","is_protected":false,"builtin":false,"updated_at":"2026-12-19T11:30:00Z"}'
fi`)
	client := NewClient(WithCLI(command))

	if _, err := client.CreatePrompt(context.Background(), "custom", "Be helpful.", ""); err != nil {
		t.Fatalf("CreatePrompt: %v", err)
	}
	requireArgs(t, logPath, "--create-prompt", "custom", "--prompt-text", "Be helpful.", "--json")
}

func TestCLIUpdatePromptArgsAndParsing(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--update-prompt" ]; then
echo '{"type":"prompt","key":"custom","label":"Concise","prompt":"Be concise.","is_protected":false,"builtin":false,"updated_at":"2026-12-20T09:00:00Z"}'
fi`)
	client := NewClient(WithCLI(command))

	prompt, err := client.UpdatePrompt(context.Background(), "custom", "Be concise.", "Concise")
	if err != nil {
		t.Fatalf("UpdatePrompt: %v", err)
	}
	if prompt.Key != "custom" || prompt.Label != "Concise" || prompt.Prompt != "Be concise." {
		t.Fatalf("prompt = %+v", prompt)
	}
	requireArgs(t, logPath, "--update-prompt", "custom", "--prompt-text", "Be concise.", "--prompt-label", "Concise", "--json")
}

func TestCLIUpdatePromptOmitsEmptyLabel(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--update-prompt" ]; then
echo '{"type":"prompt","key":"custom","label":"Custom","prompt":"Be concise.","is_protected":false,"builtin":false,"updated_at":"2026-12-20T09:00:00Z"}'
fi`)
	client := NewClient(WithCLI(command))

	updated, err := client.UpdatePrompt(context.Background(), "custom", "Be concise.", "")
	if err != nil {
		t.Fatalf("UpdatePrompt: %v", err)
	}
	if updated.Label != "Custom" {
		t.Fatalf("label = %q, want preserved existing label", updated.Label)
	}
	requireArgs(t, logPath, "--update-prompt", "custom", "--prompt-text", "Be concise.", "--json")
}

func TestCLIDeletePrompt(t *testing.T) {
	command, logPath := newFakeCLI(t, `if [ "$1" = "--delete-prompt" ]; then
echo '{"type":"prompt_deleted","key":"custom"}'
fi`)
	client := NewClient(WithCLI(command))

	if err := client.DeletePrompt(context.Background(), "custom"); err != nil {
		t.Fatalf("DeletePrompt: %v", err)
	}
	requireArgs(t, logPath, "--delete-prompt", "custom", "--json")
}

func TestCLIPromptProtectedError(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--update-prompt" ]; then
echo '{"type":"error","message":"Prompt system is protected"}'
exit 1
fi`)
	client := NewClient(WithCLI(command))

	_, err := client.UpdatePrompt(context.Background(), "system", "Changed", "")
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if cliErr.ExitCode != 1 || cliErr.Message != "Prompt system is protected" {
		t.Fatalf("CLIError = %+v", cliErr)
	}
}

func TestCLIDeletePromptProtectedError(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--delete-prompt" ]; then
echo '{"type":"error","message":"Built-in prompts cannot be deleted"}'
exit 1
fi`)
	client := NewClient(WithCLI(command))

	err := client.DeletePrompt(context.Background(), "system")
	var cliErr *CLIError
	if !errors.As(err, &cliErr) {
		t.Fatalf("error = %T %v, want *CLIError", err, err)
	}
	if cliErr.ExitCode != 1 || cliErr.Message != "Built-in prompts cannot be deleted" {
		t.Fatalf("CLIError = %+v", cliErr)
	}
}

func TestCLIPromptRequiresKey(t *testing.T) {
	command, logPath := newFakeCLI(t, `echo '{"type":"prompt"}'`)
	client := NewClient(WithCLI(command))
	calls := []struct {
		name string
		call func() error
	}{
		{"get", func() error { _, err := client.GetPrompt(context.Background(), " "); return err }},
		{"create", func() error { _, err := client.CreatePrompt(context.Background(), "", "body", ""); return err }},
		{"update", func() error { _, err := client.UpdatePrompt(context.Background(), "", "body", ""); return err }},
		{"delete", func() error { return client.DeletePrompt(context.Background(), " ") }},
	}
	for _, test := range calls {
		err := test.call()
		var cliErr *CLIError
		if !errors.As(err, &cliErr) {
			t.Fatalf("%s: error = %T %v, want *CLIError", test.name, err, err)
		}
		if cliErr.ExitCode != -1 || !strings.Contains(cliErr.Message, "prompt key") {
			t.Fatalf("%s: CLIError = %+v", test.name, cliErr)
		}
	}
	if len(readArgs(t, logPath)) != 0 {
		t.Fatal("CLI should not run when validation fails")
	}
}
