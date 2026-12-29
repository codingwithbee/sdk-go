package bee

import "context"

// transport is the runtime-selected backend implementation. Client swaps the
// concrete transport when UseCli or UseApi is called.
type transport interface {
	Version(ctx context.Context) (VersionInfo, error)
	ListTools(ctx context.Context) ([]string, error)
	ListWorkspaces(ctx context.Context) ([]Workspace, error)
	CreateWorkspace(ctx context.Context, name string, directories []string) (Workspace, error)
	DeleteWorkspace(ctx context.Context, idOrName string) error

	ListChats(ctx context.Context, workspace string) ([]Chat, error)
	CreateChat(ctx context.Context, workspace, title string) (Chat, error)
	GetChat(ctx context.Context, chatID string) (Chat, error)
	DeleteChat(ctx context.Context, chatID string) error

	SendMessage(ctx context.Context, chatID, prompt string, options MessageOptions) (MessageResult, error)
	StreamMessage(ctx context.Context, chatID, prompt string, onEvent func(StreamEvent)) error
	ImportConversation(ctx context.Context, chatID string, content []byte, format string) (ConversationImportResult, error)
	Usage(ctx context.Context) (UsageSummary, error)
	SetCompactionModel(ctx context.Context, provider, model string) (CompactionModel, error)
	ResetCompactionModel(ctx context.Context) (CompactionModel, error)

	ListPrompts(ctx context.Context) ([]PromptSummary, error)
	GetPrompt(ctx context.Context, key string) (Prompt, error)
	CreatePrompt(ctx context.Context, key, prompt, label string) (Prompt, error)
	UpdatePrompt(ctx context.Context, key, prompt, label string) (Prompt, error)
	DeletePrompt(ctx context.Context, key string) error

	CheckUpdate(ctx context.Context) (UpdateInfo, error)
	Update(ctx context.Context, onProgress func(UpdateProgress)) (UpdateResult, error)
}
