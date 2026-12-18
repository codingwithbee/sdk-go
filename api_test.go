package bee

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newJSONServer starts a test server and fails the test on unexpected paths.
func newJSONServer(t *testing.T, wantMethod, wantPath string, wantBody map[string]any, status int, response string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != wantMethod {
			t.Errorf("method = %s, want %s", r.Method, wantMethod)
		}
		if r.URL.Path != wantPath {
			t.Errorf("path = %s, want %s", r.URL.Path, wantPath)
		}
		if wantBody != nil {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode request body: %v", err)
			}
			for key, want := range wantBody {
				got, ok := body[key]
				if !ok {
					t.Errorf("request body missing %q: %#v", key, body)
					continue
				}
				if fmt.Sprint(got) != fmt.Sprint(want) {
					t.Errorf("body[%q] = %#v, want %#v", key, got, want)
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestAPIVersion(t *testing.T) {
	server := newJSONServer(t, http.MethodGet, "/v1/version", nil, http.StatusOK,
		`{"api_version":"0.1.0","agent_version":"0.2.0","api_path_version":"v1","supported_api_versions":["v1"]}`)
	client := NewClient(WithAPI(server.URL))

	info, err := client.Version(context.Background())
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	want := VersionInfo{Frontend: FrontendAPI, Version: "0.1.0", AgentVersion: "0.2.0", Backend: BackendAPI}
	if info != want {
		t.Fatalf("Version = %+v, want %+v", info, want)
	}
}

func TestAPIListTools(t *testing.T) {
	server := newJSONServer(t, http.MethodGet, "/v1/tools", nil, http.StatusOK, `{"tools":["bash","read"]}`)
	client := NewClient(WithAPI(server.URL))

	tools, err := client.ListTools(context.Background())
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if strings.Join(tools, ",") != "bash,read" {
		t.Fatalf("tools = %v", tools)
	}
}

func TestAPIListWorkspaces(t *testing.T) {
	server := newJSONServer(t, http.MethodGet, "/v1/workspaces", nil, http.StatusOK,
		`{"workspaces":[{"id":"w1","name":"Demo","path":"/work/demo","directories":["/work/demo"],"icon":"folder"}]}`)
	client := NewClient(WithAPI(server.URL))

	workspaces, err := client.ListWorkspaces(context.Background())
	if err != nil {
		t.Fatalf("ListWorkspaces: %v", err)
	}
	if len(workspaces) != 1 || workspaces[0].ID != "w1" || workspaces[0].Name != "Demo" {
		t.Fatalf("workspaces = %+v", workspaces)
	}
	if len(workspaces[0].Directories) != 1 || workspaces[0].Directories[0] != "/work/demo" {
		t.Fatalf("directories = %v", workspaces[0].Directories)
	}
}

func TestAPICreateWorkspace(t *testing.T) {
	server := newJSONServer(t, http.MethodPost, "/v1/workspaces",
		map[string]any{"name": "Demo", "path": "/work/a", "directories": []any{"/work/b"}},
		http.StatusCreated,
		`{"id":"w1","name":"Demo","directories":["/work/a","/work/b"]}`)
	client := NewClient(WithAPI(server.URL))

	workspace, err := client.CreateWorkspace(context.Background(), "Demo", []string{"/work/a", "/work/b"})
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if workspace.ID != "w1" || workspace.Name != "Demo" {
		t.Fatalf("workspace = %+v", workspace)
	}
}

func TestAPICreateWorkspaceValidation(t *testing.T) {
	client := NewClient(WithAPI("http://127.0.0.1:1"))
	_, err := client.CreateWorkspace(context.Background(), "Demo", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.Code != "invalid_argument" {
		t.Fatalf("APIError = %+v", apiErr)
	}
}

func TestAPIErrorResponse(t *testing.T) {
	server := newJSONServer(t, http.MethodPost, "/v1/workspaces", nil, http.StatusConflict,
		`{"code":"workspace_name_conflict","message":"A workspace named Demo already exists.","details":{"name":"Demo"}}`)
	client := NewClient(WithAPI(server.URL))

	_, err := client.CreateWorkspace(context.Background(), "Demo", []string{"/work/a"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.Status != http.StatusConflict || apiErr.Code != "workspace_name_conflict" {
		t.Fatalf("APIError = %+v", apiErr)
	}
	if !strings.Contains(apiErr.Message, "already exists") {
		t.Fatalf("message = %q", apiErr.Message)
	}
	details, ok := apiErr.Details.(map[string]any)
	if !ok || details["name"] != "Demo" {
		t.Fatalf("details = %#v", apiErr.Details)
	}
}

func TestAPIDeleteWorkspaceEscapesPath(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s", r.Method)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client := NewClient(WithAPI(server.URL))

	if err := client.DeleteWorkspace(context.Background(), "a/b c"); err != nil {
		t.Fatalf("DeleteWorkspace: %v", err)
	}
	if gotPath != "/v1/workspaces/a%2Fb%20c" {
		t.Fatalf("path = %q", gotPath)
	}
}

func TestAPIListChats(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/v1/chats" {
			t.Errorf("path = %q, want /v1/chats", r.URL.Path)
		}
		if got := r.URL.Query().Get("workspace"); got != "w1" {
			t.Errorf("workspace query = %q, want w1", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"workspace":{"id":"w1","name":"Demo"},"workspace_id":"w1","chats":[{"id":"c1","workspace_id":"w1","title":"First"}]}`)
	}))
	defer server.Close()
	client := NewClient(WithAPI(server.URL))

	chats, err := client.ListChats(context.Background(), "w1")
	if err != nil {
		t.Fatalf("ListChats: %v", err)
	}
	if len(chats) != 1 || chats[0] != (Chat{ID: "c1", WorkspaceID: "w1", Title: "First"}) {
		t.Fatalf("chats = %+v", chats)
	}
}

func TestAPICreateChat(t *testing.T) {
	server := newJSONServer(t, http.MethodPost, "/v1/chats",
		map[string]any{"workspace": "w1", "title": "Planning"},
		http.StatusCreated,
		`{"id":"c1","workspace_id":"w1","title":"Planning"}`)
	client := NewClient(WithAPI(server.URL))

	chat, err := client.CreateChat(context.Background(), "w1", "Planning")
	if err != nil {
		t.Fatalf("CreateChat: %v", err)
	}
	if chat != (Chat{ID: "c1", WorkspaceID: "w1", Title: "Planning"}) {
		t.Fatalf("chat = %+v", chat)
	}
}

func TestAPIGetChat(t *testing.T) {
	server := newJSONServer(t, http.MethodGet, "/v1/chats/c1", nil, http.StatusOK,
		`{"conversation":{"id":"c1","workspace_id":"w1","title":"History"},"messages":[],"workspace":{"id":"w1"}}`)
	client := NewClient(WithAPI(server.URL))

	chat, err := client.GetChat(context.Background(), "c1")
	if err != nil {
		t.Fatalf("GetChat: %v", err)
	}
	if chat != (Chat{ID: "c1", WorkspaceID: "w1", Title: "History"}) {
		t.Fatalf("chat = %+v", chat)
	}
}

func TestAPIDeleteChat(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client := NewClient(WithAPI(server.URL))

	if err := client.DeleteChat(context.Background(), "c1"); err != nil {
		t.Fatalf("DeleteChat: %v", err)
	}
	if gotPath != "/v1/chats/c1" {
		t.Fatalf("path = %q", gotPath)
	}
}

func TestAPISendMessageBodyAndResult(t *testing.T) {
	server := newJSONServer(t, http.MethodPost, "/v1/chats/c1/messages",
		map[string]any{"text": "Hi", "provider": "fake", "model": "m", "auto_approve": "true", "images": "[/a.png /b.png]"},
		http.StatusOK,
		`{"chat":"c1","text":"Hello","ok":true,"events":[{"type":"message_delta","text":"Hello"}]}`)
	client := NewClient(WithAPI(server.URL))

	result, err := client.SendMessage(context.Background(), "c1", "Hi", MessageOptions{
		Provider: "fake",
		Model:    "m",
		Yes:      true,
		Images:   []string{"/a.png", "/b.png"},
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if result.ChatID != "c1" || result.Text != "Hello" {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Events) != 1 || result.Events[0].Type != "message_delta" {
		t.Fatalf("events = %+v", result.Events)
	}
}

func TestAPISendMessageError(t *testing.T) {
	server := newJSONServer(t, http.MethodPost, "/v1/chats/c1/messages", nil, http.StatusUnprocessableEntity,
		`{"code":"send_failed","message":"provider exploded"}`)
	client := NewClient(WithAPI(server.URL))

	_, err := client.SendMessage(context.Background(), "c1", "Hi", MessageOptions{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.Status != http.StatusUnprocessableEntity || apiErr.Code != "send_failed" {
		t.Fatalf("APIError = %+v", apiErr)
	}
}

func TestAPIStreamMessage(t *testing.T) {
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chats/c1/messages/stream" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/x-ndjson")
		flusher, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, `{"type":"message_delta","text":"A"}`+"\n")
		if flusher != nil {
			flusher.Flush()
		}
		_, _ = io.WriteString(w, `{"type":"done","ok":true}`+"\n")
	}))
	defer server.Close()
	client := NewClient(WithAPI(server.URL))

	var events []StreamEvent
	err := client.StreamMessage(context.Background(), "c1", "Hi", func(event StreamEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatalf("StreamMessage: %v", err)
	}
	if len(events) != 2 || events[0].Type != "message_delta" || events[1].Type != "done" {
		t.Fatalf("events = %+v", events)
	}
	if gotBody["text"] != "Hi" {
		t.Fatalf("body = %#v", gotBody)
	}
}

func TestAPIStreamMessageErrorEvent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = io.WriteString(w, `{"type":"error","message":"stream broke"}`+"\n")
	}))
	defer server.Close()
	client := NewClient(WithAPI(server.URL))

	err := client.StreamMessage(context.Background(), "c1", "Hi", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.Code != "stream_error" || apiErr.Message != "stream broke" {
		t.Fatalf("APIError = %+v", apiErr)
	}
}

func TestAPIStreamMessageHTTPError(t *testing.T) {
	server := newJSONServer(t, http.MethodPost, "/v1/chats/c1/messages/stream", nil, http.StatusNotFound,
		`{"code":"chat_not_found","message":"Chat not found: c1"}`)
	client := NewClient(WithAPI(server.URL))

	err := client.StreamMessage(context.Background(), "c1", "Hi", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.Status != http.StatusNotFound || apiErr.Code != "chat_not_found" {
		t.Fatalf("APIError = %+v", apiErr)
	}
}

func TestAPICheckUpdate(t *testing.T) {
	server := newJSONServer(t, http.MethodGet, "/v1/update", nil, http.StatusOK,
		`{"available":true,"frontend":"bee-api","current_version":"0.1.0","latest_version":"0.2.0","current_agent_version":"0.2.0","latest_agent_version":"0.2.0","download_url":"https://example.test/bee-api"}`)
	client := NewClient(WithAPI(server.URL))

	info, err := client.CheckUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckUpdate: %v", err)
	}
	if !info.Available || info.Frontend != FrontendAPI || info.LatestVersion != "0.2.0" {
		t.Fatalf("UpdateInfo = %+v", info)
	}
}

func TestAPICheckUpdateComputesAvailability(t *testing.T) {
	server := newJSONServer(t, http.MethodGet, "/v1/update", nil, http.StatusOK,
		`{"current_version":"0.1.0","latest_version":"0.1.0","current_agent_version":"0.2.0","latest_agent_version":"0.3.0"}`)
	client := NewClient(WithAPI(server.URL))

	info, err := client.CheckUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckUpdate: %v", err)
	}
	if !info.Available {
		t.Fatal("agent version difference was not detected")
	}
	if info.Frontend != FrontendAPI {
		t.Fatalf("frontend = %q", info.Frontend)
	}
}

func TestAPIUpdate(t *testing.T) {
	server := newJSONServer(t, http.MethodPost, "/v1/update", nil, http.StatusOK,
		`{"updated":true,"restart_required":true,"version":"0.2.0","message":""}`)
	client := NewClient(WithAPI(server.URL))

	result, err := client.Update(context.Background(), nil)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !result.Updated || !result.RestartRequired || result.Version != "0.2.0" {
		t.Fatalf("UpdateResult = %+v", result)
	}
}

func TestAPIUpdateProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/update" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = io.WriteString(w, `{"type":"update_progress","phase":"downloading","received":10,"total":100}`+"\n")
		_, _ = io.WriteString(w, `{"type":"update_progress","phase":"installing","received":100}`+"\n")
		_, _ = io.WriteString(w, `{"type":"update","updated":true,"restart_required":false,"version":"0.2.0"}`+"\n")
	}))
	defer server.Close()
	client := NewClient(WithAPI(server.URL))

	var progress []UpdateProgress
	result, err := client.Update(context.Background(), func(item UpdateProgress) {
		progress = append(progress, item)
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !result.Updated || result.Version != "0.2.0" {
		t.Fatalf("result = %+v", result)
	}
	if len(progress) != 2 || progress[0].Phase != "downloading" || progress[0].Total != 100 {
		t.Fatalf("progress = %+v", progress)
	}
}

func TestAPIUpdateError(t *testing.T) {
	server := newJSONServer(t, http.MethodPost, "/v1/update", nil, http.StatusInternalServerError,
		`{"code":"update_failed","message":"disk full"}`)
	client := NewClient(WithAPI(server.URL))

	_, err := client.Update(context.Background(), nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.Status != http.StatusInternalServerError || apiErr.Code != "update_failed" {
		t.Fatalf("APIError = %+v", apiErr)
	}
}

func TestAPIBaseURLWithVersionSuffix(t *testing.T) {
	server := newJSONServer(t, http.MethodGet, "/v1/tools", nil, http.StatusOK, `{"tools":["read"]}`)
	client := NewClient(WithAPI(server.URL + "/v1"))

	if _, err := client.ListTools(context.Background()); err != nil {
		t.Fatalf("ListTools: %v", err)
	}
}

func TestAPIInvalidJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"tools":`)
	}))
	defer server.Close()
	client := NewClient(WithAPI(server.URL))

	_, err := client.ListTools(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.Code != "invalid_response" {
		t.Fatalf("APIError = %+v", apiErr)
	}
}

func TestAPITransportError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	serverURL := server.URL
	server.Close()

	client := NewClient(WithAPI(serverURL))
	_, err := client.ListTools(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.Code != "transport_error" {
		t.Fatalf("APIError = %+v", apiErr)
	}
}

func TestAPIContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer server.Close()
	client := NewClient(WithAPI(server.URL))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := client.ListTools(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
}

func TestAPIListChatsEncodesWorkspaceQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("workspace"); got != "Demo Workspace" {
			t.Errorf("workspace = %q", got)
		}
		if got := r.URL.Query().Get("workspace"); got == "" {
			t.Error("missing workspace query")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"chats":[]}`)
	}))
	defer server.Close()
	client := NewClient(WithAPI(server.URL))

	if _, err := client.ListChats(context.Background(), "Demo Workspace"); err != nil {
		t.Fatalf("ListChats: %v", err)
	}
}

func TestAPICreateWorkspaceSingleDirectoryMapping(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/workspaces" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"w1","name":"Demo","directories":["/work/only"]}`)
	}))
	defer server.Close()
	client := NewClient(WithAPI(server.URL))

	if _, err := client.CreateWorkspace(context.Background(), "Demo", []string{"/work/only"}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if body["path"] != "/work/only" {
		t.Fatalf("path = %#v", body["path"])
	}
	directories, ok := body["directories"].([]any)
	if !ok || len(directories) != 0 {
		t.Fatalf("directories = %#v, want empty array", body["directories"])
	}
}

func TestAPICreateChatOmitsTitleWhenEmpty(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"c1","workspace_id":"w1","title":"New chat"}`)
	}))
	defer server.Close()
	client := NewClient(WithAPI(server.URL))

	if _, err := client.CreateChat(context.Background(), "w1", ""); err != nil {
		t.Fatalf("CreateChat: %v", err)
	}
	if _, present := body["title"]; present {
		t.Fatalf("empty title should be omitted: %#v", body)
	}
	if body["workspace"] != "w1" {
		t.Fatalf("workspace = %#v", body["workspace"])
	}
}

func TestAPICheckUpdateCorrectsFalseAvailability(t *testing.T) {
	server := newJSONServer(t, http.MethodGet, "/v1/update", nil, http.StatusOK,
		`{"available":false,"current_version":"0.1.0","latest_version":"0.2.0","current_agent_version":"0.2.0","latest_agent_version":"0.2.0"}`)
	client := NewClient(WithAPI(server.URL))

	info, err := client.CheckUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckUpdate: %v", err)
	}
	if !info.Available {
		t.Fatal("availability should be corrected when the latest version differs")
	}
}

func TestAPIUsage(t *testing.T) {
	server := newJSONServer(t, http.MethodGet, "/v1/usage", nil, http.StatusOK,
		`{"tokens":150,"cost":0.01,"input_tokens":100,"output_tokens":50,"cached_input_tokens":2,"models":["fake/fake-model"],"days":[{"date":"2026-12-18","tokens":150,"cost":0.01,"input_tokens":100,"output_tokens":50,"cached_input_tokens":2,"models":{"fake/fake-model":{"tokens":150,"cost":0.01,"input_tokens":100,"output_tokens":50,"cached_input_tokens":2}}}]}`)
	client := NewClient(WithAPI(server.URL))
	usage, err := client.Usage(context.Background())
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if usage.Tokens != 150 || usage.InputTokens != 100 || len(usage.Days) != 1 {
		t.Fatalf("usage = %+v", usage)
	}
	if usage.Days[0].Models["fake/fake-model"].OutputTokens != 50 {
		t.Fatalf("models = %+v", usage.Days[0].Models)
	}
}

func TestAPIImportConversation(t *testing.T) {
	server := newJSONServer(t, http.MethodPost, "/v1/chats/c1/import",
		map[string]any{"content_base64": "e30=", "format": "generic"},
		http.StatusOK,
		`{"chat_id":"c1","format":"generic","imported":2,"skipped":1}`)
	client := NewClient(WithAPI(server.URL))
	result, err := client.ImportConversation(context.Background(), "c1", []byte("{}"), "generic")
	if err != nil {
		t.Fatalf("ImportConversation: %v", err)
	}
	if result.ChatID != "c1" || result.Imported != 2 || result.Skipped != 1 {
		t.Fatalf("result = %+v", result)
	}
}

func TestAPICompactionModelSetAndReset(t *testing.T) {
	var calls int
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/settings/compaction-model" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPut:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode body: %v", err)
			}
			if fmt.Sprint(body["provider"]) != "deepseek" || fmt.Sprint(body["model"]) != "deepseek-flash" {
				t.Errorf("body = %#v", body)
			}
			_, _ = io.WriteString(w, `{"compaction_provider":"deepseek","compaction_model":"deepseek-flash"}`)
		case http.MethodDelete:
			_, _ = io.WriteString(w, `{"compaction_provider":"","compaction_model":""}`)
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
	}))
	t.Cleanup(server.Close)
	serverURL = server.URL
	client := NewClient(WithAPI(serverURL))
	model, err := client.SetCompactionModel(context.Background(), "deepseek", "deepseek-flash")
	if err != nil || model.Provider != "deepseek" || model.Model != "deepseek-flash" {
		t.Fatalf("SetCompactionModel = %+v, %v", model, err)
	}
	reset, err := client.ResetCompactionModel(context.Background())
	if err != nil || reset.Provider != "" || reset.Model != "" {
		t.Fatalf("ResetCompactionModel = %+v, %v", reset, err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d", calls)
	}
}
