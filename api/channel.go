package handler

import (
	"fmt"
	"html"
	"log"
	"strings"
)

type channelTranslationPayload struct {
	Text string `json:"text"`
	SourceChatID int64 `json:"source_chat_id"`
	SourceMessageID int `json:"source_message_id"`
}

func channelTranslationKey(id string) string { return "visora:v1:channel_translation:" + id }

// handleChannelPost attaches a blue Translate button to channel text and captions.
// The bot must be an administrator with permission to edit messages in the channel.
func handleChannelPost(m *Message) {
	if m == nil || m.Chat.ID == 0 || m.MessageID == 0 { return }
	body := strings.TrimSpace(m.Text)
	if body == "" { body = strings.TrimSpace(m.Caption) }
	if body == "" { return }
	store := NewRedisStore()
	if !store.Ready() { log.Printf("channel translate: Redis is not configured"); return }
	id := randomCode(10)
	payload := channelTranslationPayload{Text: body, SourceChatID: m.Chat.ID, SourceMessageID: m.MessageID}
	if err := store.Set(channelTranslationKey(id), payload); err != nil {
		log.Printf("save channel translation payload: %v", err)
		return
	}
	kb := &InlineKeyboardMarkup{InlineKeyboard: [][]InlineButton{{
		{Text: "Translate", CallbackData: "ct:" + id, Style: "primary"},
	}}}
	if err := editMessageReplyMarkup(m.Chat.ID, m.MessageID, kb); err != nil {
		log.Printf("attach Translate button: %v", err)
	}
}

func handleChannelTranslation(cq *CallbackQuery, store *RedisStore, p *UserProfile) {
	id := strings.TrimPrefix(cq.Data, "ct:")
	var payload channelTranslationPayload
	found, err := store.Get(channelTranslationKey(id), &payload)
	if err != nil || !found || strings.TrimSpace(payload.Text) == "" {
		answerCallback(cq.ID, "تعذر العثور على نص الاقتباس. أعد المحاولة من المنشور.")
		return
	}
	dst := p.TargetLanguage
	if dst == "" { dst = "ar" }
	src := detectLanguage(payload.Text)
	if src == dst {
		answerCallback(cq.ID, "النص مكتوب بالفعل باللغة المختارة.")
		return
	}
	translated, err := translateText(payload.Text, src, dst)
	if err != nil {
		answerCallback(cq.ID, "تعذرت الترجمة الآن. حاول مجدداً.")
		return
	}
	name := languageName(dst)
	msg := fmt.Sprintf("🌐 <b>Translation · %s</b>\n\n%s\n\n<blockquote>%s</blockquote>",
		html.EscapeString(name), html.EscapeString(translated), html.EscapeString(payload.Text))
	if err := sendMessage(int64(cq.From.ID), msg, nil); err != nil {
		answerCallback(cq.ID, "ابدأ محادثة البوت أولاً عبر /start ثم اضغط Translate مجدداً.")
		return
	}
	answerCallback(cq.ID, "تم إرسال الترجمة إلى محادثتك الخاصة ✓")
	appendHistory(p, "channel", payload.Text, translated, src, dst)
	if err := store.SaveProfile(p); err != nil { log.Printf("save channel translation history: %v", err) }
}
