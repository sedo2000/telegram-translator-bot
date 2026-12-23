package handler

type Update struct {
	UpdateID int `json:"update_id"`
	Message *Message `json:"message"`
	ChannelPost *Message `json:"channel_post"`
	CallbackQuery *CallbackQuery `json:"callback_query"`
}
type TelegramUser struct {
	ID int64 `json:"id"`
	IsBot bool `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username string `json:"username"`
	Title string `json:"title"`
}
type Chat struct {
	ID int64 `json:"id"`
	Type string `json:"type"`
	Title string `json:"title"`
	Username string `json:"username"`
}
type TelegramFile struct {
	FileID string `json:"file_id"`
	FileName string `json:"file_name"`
	MimeType string `json:"mime_type"`
	FileSize int64 `json:"file_size"`
}
type PhotoSize struct {
	FileID string `json:"file_id"`
	FileSize int64 `json:"file_size"`
}
type Message struct {
	MessageID int `json:"message_id"`
	From *TelegramUser `json:"from"`
	Chat Chat `json:"chat"`
	Text string `json:"text"`
	Caption string `json:"caption"`
	Photo []PhotoSize `json:"photo"`
	Document *TelegramFile `json:"document"`
	Voice *TelegramFile `json:"voice"`
	Audio *TelegramFile `json:"audio"`
	Video *TelegramFile `json:"video"`
	Animation *TelegramFile `json:"animation"`
	Sticker *TelegramFile `json:"sticker"`
	ReplyToMessage *Message `json:"reply_to_message"`
}
type CallbackQuery struct {
	ID string `json:"id"`
	From TelegramUser `json:"from"`
	Data string `json:"data"`
	Message *Message `json:"message"`
}
type InlineButton struct {
	Text string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
	URL string `json:"url,omitempty"`
	Style string `json:"style,omitempty"`
}
type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineButton `json:"inline_keyboard"`
}
type UserProfile struct {
	TelegramID int64 `json:"telegram_id"`
	FirstName string `json:"first_name"`
	Username string `json:"username,omitempty"`
	TargetLanguage string `json:"target_language"`
	TranslationStyle string `json:"translation_style"`
	SaveHistory bool `json:"save_history"`
	ActiveConversation string `json:"active_conversation,omitempty"`
	Channels []string `json:"channels,omitempty"`
	PendingAction string `json:"pending_action,omitempty"`
	DraftChannel string `json:"draft_channel,omitempty"`
	DraftText string `json:"draft_text,omitempty"`
	History []HistoryItem `json:"history,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}
type HistoryItem struct {
	ID string `json:"id"`
	Kind string `json:"kind"`
	Original string `json:"original"`
	Translated string `json:"translated"`
	SourceLang string `json:"source_language"`
	TargetLang string `json:"target_language"`
	CreatedAt string `json:"created_at"`
}
type Conversation struct {
	ID string `json:"id"`
	CreatorID int64 `json:"creator_id"`
	Members []int64 `json:"members"`
	Status string `json:"status"`
	CreatedAt string `json:"created_at"`
}
