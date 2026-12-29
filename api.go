package bee

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// apiTransport implements transport against the Bee HTTP API. Every request is
// prefixed with the /v1 path version unless the configured base URL already ends
// with it.
type apiTransport struct {
	baseURL string
	client  *http.Client
}

// newAPITransport builds an HTTP transport.
func newAPITransport(baseURL string, client *http.Client) *apiTransport {
	if client == nil {
		client = &http.Client{}
	}
	return &apiTransport{baseURL: normalizeBaseURL(baseURL), client: client}
}

// Version calls GET /v1/version.
func (t *apiTransport) Version(ctx context.Context) (VersionInfo, error) {
	payload, err := t.doJSON(ctx, http.MethodGet, "/version", nil, nil)
	if err != nil {
		return VersionInfo{}, err
	}
	return VersionInfo{
		Frontend:     FrontendAPI,
		Version:      str(payload, "api_version", "version"),
		AgentVersion: str(payload, "agent_version", "agent"),
		Backend:      BackendAPI,
	}, nil
}

// ListTools calls GET /v1/tools.
func (t *apiTransport) ListTools(ctx context.Context) ([]string, error) {
	payload, err := t.doJSON(ctx, http.MethodGet, "/tools", nil, nil)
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

// ListWorkspaces calls GET /v1/workspaces.
func (t *apiTransport) ListWorkspaces(ctx context.Context) ([]Workspace, error) {
	payload, err := t.doJSON(ctx, http.MethodGet, "/workspaces", nil, nil)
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

// CreateWorkspace calls POST /v1/workspaces.
func (t *apiTransport) CreateWorkspace(ctx context.Context, name string, directories []string) (Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Workspace{}, &APIError{Code: "invalid_argument", Message: "workspace name is required"}
	}
	directories = compactStrings(directories)
	if len(directories) == 0 {
		return Workspace{}, &APIError{Code: "invalid_argument", Message: "at least one workspace directory is required"}
	}
	body := map[string]any{
		"name":        name,
		"path":        directories[0],
		"directories": directories[1:],
	}
	payload, err := t.doJSON(ctx, http.MethodPost, "/workspaces", nil, body)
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
	if len(workspace.Directories) == 0 {
		workspace.Directories = append([]string(nil), directories...)
	}
	return workspace, nil
}

// DeleteWorkspace calls DELETE /v1/workspaces/{idOrName}.
func (t *apiTransport) DeleteWorkspace(ctx context.Context, idOrName string) error {
	idOrName = strings.TrimSpace(idOrName)
	if idOrName == "" {
		return &APIError{Code: "invalid_argument", Message: "workspace id or name is required"}
	}
	return t.doOnly(ctx, http.MethodDelete, "/workspaces/"+url.PathEscape(idOrName), nil)
}

// ListChats calls GET /v1/chats?workspace={workspace}.
func (t *apiTransport) ListChats(ctx context.Context, workspace string) ([]Chat, error) {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		return nil, &APIError{Code: "invalid_argument", Message: "workspace is required"}
	}
	query := url.Values{"workspace": []string{workspace}}
	payload, err := t.doJSON(ctx, http.MethodGet, "/chats", query, nil)
	if err != nil {
		return nil, err
	}
	fallback := str(payload, "workspace_id")
	if nested, ok := objectAt(payload, "workspace"); ok {
		if id := str(nested, "id"); id != "" {
			fallback = id
		}
	}
	if fallback == "" {
		fallback = workspace
	}
	entries := anyObjectsAt(payload, "chats")
	chats := make([]Chat, 0, len(entries))
	for _, entry := range entries {
		chat := chatFromMap(entry, fallback)
		if chat.WorkspaceID == "" {
			chat.WorkspaceID = fallback
		}
		chats = append(chats, chat)
	}
	return chats, nil
}

// CreateChat calls POST /v1/chats.
func (t *apiTransport) CreateChat(ctx context.Context, workspace, title string) (Chat, error) {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		return Chat{}, &APIError{Code: "invalid_argument", Message: "workspace is required"}
	}
	body := map[string]any{"workspace": workspace}
	if title != "" {
		body["title"] = title
	}
	payload, err := t.doJSON(ctx, http.MethodPost, "/chats", nil, body)
	if err != nil {
		return Chat{}, err
	}
	if nested, ok := objectAt(payload, "conversation"); ok {
		payload = nested
	}
	chat := chatFromMap(payload, workspace)
	if chat.WorkspaceID == "" {
		chat.WorkspaceID = workspace
	}
	if chat.Title == "" {
		chat.Title = title
	}
	return chat, nil
}

// GetChat calls GET /v1/chats/{chatID}.
func (t *apiTransport) GetChat(ctx context.Context, chatID string) (Chat, error) {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return Chat{}, &APIError{Code: "invalid_argument", Message: "chat id is required"}
	}
	payload, err := t.doJSON(ctx, http.MethodGet, "/chats/"+url.PathEscape(chatID), nil, nil)
	if err != nil {
		return Chat{}, err
	}
	fallback := str(payload, "workspace_id")
	if nested, ok := objectAt(payload, "workspace"); ok {
		if id := str(nested, "id"); id != "" {
			fallback = id
		}
	}
	if nested, ok := objectAt(payload, "conversation"); ok {
		chat := chatFromMap(nested, fallback)
		if chat.ID == "" {
			chat.ID = chatID
		}
		return chat, nil
	}
	chat := chatFromMap(payload, fallback)
	if chat.ID == "" {
		chat.ID = chatID
	}
	return chat, nil
}

// DeleteChat calls DELETE /v1/chats/{chatID}.
func (t *apiTransport) DeleteChat(ctx context.Context, chatID string) error {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return &APIError{Code: "invalid_argument", Message: "chat id is required"}
	}
	return t.doOnly(ctx, http.MethodDelete, "/chats/"+url.PathEscape(chatID), nil)
}

// SendMessage calls POST /v1/chats/{chatID}/messages.
func (t *apiTransport) SendMessage(ctx context.Context, chatID, prompt string, options MessageOptions) (MessageResult, error) {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return MessageResult{}, &APIError{Code: "invalid_argument", Message: "chat id is required"}
	}
	payload, err := t.doJSON(ctx, http.MethodPost, "/chats/"+url.PathEscape(chatID)+"/messages", nil, messageBody(prompt, options))
	if err != nil {
		return MessageResult{}, err
	}
	if ok, present := boolean(payload, "ok"); present && !ok {
		message := str(payload, "error")
		if message == "" {
			message = "the run failed"
		}
		return MessageResult{}, &APIError{Status: http.StatusUnprocessableEntity, Code: "send_failed", Message: message}
	}
	result := MessageResult{
		ChatID: str(payload, "chat", "chat_id"),
		Text:   str(payload, "text"),
	}
	if result.ChatID == "" {
		result.ChatID = chatID
	}
	for _, entry := range objectsAt(payload, "events") {
		result.Events = append(result.Events, StreamEvent{Type: str(entry, "type"), Data: entry})
	}
	return result, nil
}

// StreamMessage calls POST /v1/chats/{chatID}/messages/stream and forwards each
// NDJSON bee.stream event.
func (t *apiTransport) StreamMessage(ctx context.Context, chatID, prompt string, onEvent func(StreamEvent)) error {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return &APIError{Code: "invalid_argument", Message: "chat id is required"}
	}
	response, err := t.do(ctx, http.MethodPost, "/chats/"+url.PathEscape(chatID)+"/messages/stream", nil, messageBody(prompt, MessageOptions{}))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, _ := io.ReadAll(response.Body)
		return apiErrorFromResponse(response.StatusCode, data)
	}
	var streamMessage string
	scanErr := forEachJSONLine(response.Body, func(event map[string]any) error {
		eventType := str(event, "type")
		if eventType == "error" {
			if streamMessage == "" {
				streamMessage = str(event, "message")
				if streamMessage == "" {
					streamMessage = "the API reported an error"
				}
			}
			return nil
		}
		if onEvent != nil {
			onEvent(StreamEvent{Type: eventType, Data: event})
		}
		return nil
	})
	if requestContext := nonNilContext(ctx); requestContext.Err() != nil {
		return requestContext.Err()
	}
	if streamMessage != "" {
		return &APIError{Status: response.StatusCode, Code: "stream_error", Message: streamMessage}
	}
	if scanErr != nil {
		return &APIError{
			Status:  response.StatusCode,
			Code:    "invalid_stream",
			Message: fmt.Sprintf("invalid bee.stream response: %v", scanErr),
			Cause:   scanErr,
		}
	}
	return nil
}

// ImportConversation calls POST /v1/chats/{chatID}/import.
func (t *apiTransport) ImportConversation(ctx context.Context, chatID string, content []byte, format string) (ConversationImportResult, error) {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return ConversationImportResult{}, &APIError{Code: "invalid_argument", Message: "chat id is required"}
	}
	format = strings.TrimSpace(format)
	if format == "" {
		format = "auto"
	}
	body := map[string]any{
		"content_base64": base64.StdEncoding.EncodeToString(content),
		"format":         format,
	}
	payload, err := t.doJSON(ctx, http.MethodPost, "/chats/"+url.PathEscape(chatID)+"/import", nil, body)
	if err != nil {
		return ConversationImportResult{}, err
	}
	result := importResultFromMap(payload)
	if result.ChatID == "" {
		result.ChatID = chatID
	}
	return result, nil
}

// Usage calls GET /v1/usage.
func (t *apiTransport) Usage(ctx context.Context) (UsageSummary, error) {
	payload, err := t.doJSON(ctx, http.MethodGet, "/usage", nil, nil)
	if err != nil {
		return UsageSummary{}, err
	}
	return usageFromMap(payload), nil
}

// SetCompactionModel calls PUT /v1/settings/compaction-model.
func (t *apiTransport) SetCompactionModel(ctx context.Context, provider, model string) (CompactionModel, error) {
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	if provider == "" || model == "" {
		return CompactionModel{}, &APIError{Code: "invalid_argument", Message: "compaction provider and model are required"}
	}
	payload, err := t.doJSON(ctx, http.MethodPut, "/settings/compaction-model", nil, map[string]any{
		"provider": provider,
		"model":    model,
	})
	if err != nil {
		return CompactionModel{}, err
	}
	return compactionModelFromMap(payload), nil
}

// ResetCompactionModel calls DELETE /v1/settings/compaction-model.
func (t *apiTransport) ResetCompactionModel(ctx context.Context) (CompactionModel, error) {
	payload, err := t.doJSON(ctx, http.MethodDelete, "/settings/compaction-model", nil, nil)
	if err != nil {
		return CompactionModel{}, err
	}
	return compactionModelFromMap(payload), nil
}

// ListPrompts calls GET /v1/prompts and returns the prompt summaries.
func (t *apiTransport) ListPrompts(ctx context.Context) ([]PromptSummary, error) {
	payload, err := t.doJSON(ctx, http.MethodGet, "/prompts", nil, nil)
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

// GetPrompt calls GET /v1/prompts/{key}.
func (t *apiTransport) GetPrompt(ctx context.Context, key string) (Prompt, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Prompt{}, &APIError{Code: "invalid_argument", Message: "prompt key is required"}
	}
	payload, err := t.doJSON(ctx, http.MethodGet, "/prompts/"+url.PathEscape(key), nil, nil)
	if err != nil {
		return Prompt{}, err
	}
	prompt := promptFromMap(payload)
	if prompt.Key == "" {
		prompt.Key = key
	}
	return prompt, nil
}

// CreatePrompt calls POST /v1/prompts. The label is omitted from the request
// body when it is empty.
func (t *apiTransport) CreatePrompt(ctx context.Context, key, prompt, label string) (Prompt, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Prompt{}, &APIError{Code: "invalid_argument", Message: "prompt key is required"}
	}
	body := map[string]any{"key": key, "prompt": prompt}
	if label != "" {
		body["label"] = label
	}
	payload, err := t.doJSON(ctx, http.MethodPost, "/prompts", nil, body)
	if err != nil {
		return Prompt{}, err
	}
	created := promptFromMap(payload)
	if created.Key == "" {
		created.Key = key
	}
	return created, nil
}

// UpdatePrompt calls PUT /v1/prompts/{key}. The label is omitted from the
// request body when it is empty so the backend keeps the existing label.
func (t *apiTransport) UpdatePrompt(ctx context.Context, key, prompt, label string) (Prompt, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Prompt{}, &APIError{Code: "invalid_argument", Message: "prompt key is required"}
	}
	body := map[string]any{"prompt": prompt}
	if label != "" {
		body["label"] = label
	}
	payload, err := t.doJSON(ctx, http.MethodPut, "/prompts/"+url.PathEscape(key), nil, body)
	if err != nil {
		return Prompt{}, err
	}
	updated := promptFromMap(payload)
	if updated.Key == "" {
		updated.Key = key
	}
	return updated, nil
}

// DeletePrompt calls DELETE /v1/prompts/{key}.
func (t *apiTransport) DeletePrompt(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return &APIError{Code: "invalid_argument", Message: "prompt key is required"}
	}
	return t.doOnly(ctx, http.MethodDelete, "/prompts/"+url.PathEscape(key), nil)
}

// CheckUpdate calls GET /v1/update.
func (t *apiTransport) CheckUpdate(ctx context.Context) (UpdateInfo, error) {
	payload, err := t.doJSON(ctx, http.MethodGet, "/update", nil, nil)
	if err != nil {
		return UpdateInfo{}, err
	}
	if nested, ok := objectAt(payload, "update"); ok {
		payload = nested
	}
	frontend := str(payload, "frontend")
	if frontend == "" {
		frontend = FrontendAPI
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

// Update calls POST /v1/update and forwards any NDJSON progress events live
// before returning the terminal update result.
func (t *apiTransport) Update(ctx context.Context, onProgress func(UpdateProgress)) (UpdateResult, error) {
	response, err := t.do(ctx, http.MethodPost, "/update", nil, nil)
	if err != nil {
		return UpdateResult{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, _ := io.ReadAll(response.Body)
		return UpdateResult{}, apiErrorFromResponse(response.StatusCode, data)
	}

	var update UpdateResult
	found := false
	var streamMessage string
	scanErr := forEachJSONLine(response.Body, func(event map[string]any) error {
		eventType := str(event, "type")
		if eventType == "error" {
			if streamMessage == "" {
				streamMessage = str(event, "message")
				if streamMessage == "" {
					streamMessage = "the API reported an error"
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
	if requestContext := nonNilContext(ctx); requestContext.Err() != nil {
		return update, requestContext.Err()
	}
	if streamMessage != "" {
		return update, &APIError{Status: response.StatusCode, Code: "update_failed", Message: streamMessage}
	}
	if scanErr != nil {
		return update, &APIError{
			Status:  response.StatusCode,
			Code:    "invalid_response",
			Message: fmt.Sprintf("invalid update response: %v", scanErr),
			Cause:   scanErr,
		}
	}
	if !found {
		return update, &APIError{
			Status:  response.StatusCode,
			Code:    "invalid_response",
			Message: "update did not report a result",
		}
	}
	return update, nil
}

// messageBody builds the shared send/stream request body.
func messageBody(prompt string, options MessageOptions) map[string]any {
	body := map[string]any{"text": prompt}
	if options.Provider != "" {
		body["provider"] = options.Provider
	}
	if options.Model != "" {
		body["model"] = options.Model
	}
	if options.Yes {
		body["auto_approve"] = true
	}
	if len(options.Images) > 0 {
		body["images"] = append([]string(nil), options.Images...)
	}
	return body
}

// doJSON performs a request and decodes a successful JSON object response.
func (t *apiTransport) doJSON(ctx context.Context, method, path string, query url.Values, body any) (map[string]any, error) {
	response, err := t.do(ctx, method, path, query, body)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, readErr := io.ReadAll(response.Body)
	if requestContext := nonNilContext(ctx); requestContext.Err() != nil {
		return nil, requestContext.Err()
	}
	if readErr != nil {
		return nil, &APIError{
			Status:  response.StatusCode,
			Code:    "transport_error",
			Message: readErr.Error(),
			Cause:   readErr,
		}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, apiErrorFromResponse(response.StatusCode, data)
	}
	payload, decodeErr := decodeObject(data)
	if decodeErr != nil {
		return nil, &APIError{
			Status:  response.StatusCode,
			Code:    "invalid_response",
			Message: fmt.Sprintf("invalid JSON response: %v", decodeErr),
			Cause:   decodeErr,
		}
	}
	return payload, nil
}

// doOnly performs a request and validates the status without requiring a body.
func (t *apiTransport) doOnly(ctx context.Context, method, path string, body any) error {
	response, err := t.do(ctx, method, path, nil, body)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, readErr := io.ReadAll(response.Body)
	if requestContext := nonNilContext(ctx); requestContext.Err() != nil {
		return requestContext.Err()
	}
	if readErr != nil {
		return &APIError{
			Status:  response.StatusCode,
			Code:    "transport_error",
			Message: readErr.Error(),
			Cause:   readErr,
		}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return apiErrorFromResponse(response.StatusCode, data)
	}
	return nil
}

// do sends one HTTP request and returns the open response.
func (t *apiTransport) do(ctx context.Context, method, path string, query url.Values, body any) (*http.Response, error) {
	endpoint := t.versionedURL(path)
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, &APIError{Code: "encode_error", Message: fmt.Sprintf("could not encode request body: %v", err), Cause: err}
		}
		reader = bytes.NewReader(data)
	}
	requestContext := nonNilContext(ctx)
	request, err := http.NewRequestWithContext(requestContext, method, endpoint, reader)
	if err != nil {
		return nil, &APIError{Code: "invalid_request", Message: fmt.Sprintf("could not build request: %v", err), Cause: err}
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept", "application/json")
	response, err := t.client.Do(request)
	if err != nil {
		if requestContext.Err() != nil {
			return nil, requestContext.Err()
		}
		return nil, &APIError{
			Code:    "transport_error",
			Message: fmt.Sprintf("could not reach %s: %v", t.baseURL, err),
			Cause:   err,
		}
	}
	return response, nil
}

// versionedURL joins the base URL with the /v1 prefix and path.
func (t *apiTransport) versionedURL(path string) string {
	base := strings.TrimRight(t.baseURL, "/")
	if !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base + path
}

// apiErrorFromResponse normalizes an HTTP error payload.
func apiErrorFromResponse(status int, body []byte) *APIError {
	result := &APIError{Status: status}
	if payload, err := decodeObject(body); err == nil {
		result.Code = str(payload, "code")
		result.Message = str(payload, "message", "error")
		if details, ok := payload["details"]; ok {
			result.Details = details
		}
		if nested, ok := objectAt(payload, "error"); ok {
			if result.Code == "" {
				result.Code = str(nested, "code")
			}
			if result.Message == "" {
				result.Message = str(nested, "message")
			}
		}
	}
	if result.Code == "" {
		result.Code = fmt.Sprintf("http_%d", status)
	}
	if result.Message == "" {
		result.Message = strings.TrimSpace(string(body))
	}
	if result.Message == "" {
		result.Message = http.StatusText(status)
	}
	return result
}
