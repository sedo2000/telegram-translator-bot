package handler

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func Handler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if r.URL.Path == "/api/cron" { handleCron(w,r); return }; if r.URL.Path == "/api/setup-webhook" {
			handleWebhookSetup(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ViSora webhook OK"))
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if os.Getenv("TELEGRAM_BOT_TOKEN") == "" {
		http.Error(w, "server misconfigured", http.StatusInternalServerError)
		return
	}
	if secret := os.Getenv("TELEGRAM_WEBHOOK_SECRET"); secret != "" && r.Header.Get("X-Telegram-Bot-Api-Secret-Token") != secret {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var update Update
	if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
		http.Error(w, "invalid update", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	processUpdate(update)
}

func processUpdate(u Update) {
	if u.CallbackQuery != nil {
		handleCallback(u.CallbackQuery)
		return
	}
	if u.Message != nil {
		handleMessage(u.Message)
	}
	if u.ChannelPost != nil {
		handleChannelPost(u.ChannelPost)
	}
	if u.EditedChannelPost != nil {
		handleChannelPost(u.EditedChannelPost)
	}
}

func handleMessage(m *Message) {
	if m.From == nil || m.From.IsBot || m.Chat.Type != "private" {
		return
	}
	store := NewRedisStore()
	profile, err := store.LoadProfile(m.From.ID, m.From.FirstName, m.From.Username)
	if err != nil {
		log.Printf("profile load: %v", err)
		_ = sendMessage(m.Chat.ID, "تعذر الاتصال بالتخزين حالياً. حاول بعد قليل.", nil)
		return
	}
	text := strings.TrimSpace(m.Text)
	if strings.HasPrefix(text, "/") {
		defer func(){ _ = deleteMessage(m.Chat.ID,m.MessageID) }()
		if handleAutoPublish(m,store,text) { return }
		parts := strings.Fields(text)
		command := strings.ToLower(strings.SplitN(parts[0], "@", 2)[0])
		switch command {
		case "/start":
			if len(parts) > 1 && strings.HasPrefix(parts[1], "c_") {
				joinConversation(store, profile, m.Chat.ID, strings.TrimPrefix(parts[1], "c_"))
				return
			}
			showMainMenu(m.Chat.ID)
			return
		case "/help":
			showMainMenu(m.Chat.ID)
			return
		case "/newchat":
			createConversation(store, profile, m.Chat.ID)
			return
		case "/join":
			if len(parts) > 1 {
				joinConversation(store, profile, m.Chat.ID, strings.TrimSpace(parts[1]))
			} else {
				_ = sendMessage(m.Chat.ID, "أرسل رمز الدعوة هكذا: <code>/join ABC123</code>", nil)
			}
			return
		case "/endchat":
			endConversation(store, profile, m.Chat.ID)
			return
		case "/lang":
			showLanguageMenu(m.Chat.ID)
			return
		case "/history":
			showHistory(m.Chat.ID, profile)
			return
		case "/clearhistory":
			profile.History = nil
			if err := store.SaveProfile(profile); err != nil {
				_ = sendMessage(m.Chat.ID, "تعذر حذف السجل حالياً.", nil)
			} else {
				_ = sendMessage(m.Chat.ID, "تم حذف سجل الترجمات.", nil)
			}
			return
		case "/privacy":
			_ = sendMessage(m.Chat.ID, "يحتفظ ViSora بسجل ترجماتك لتتمكن من الرجوع إليه. استخدم /clearhistory لحذفه. يمكنك إيقاف الحفظ من الإعدادات قريباً.", nil)
			return
		}
	}
	if text != "" {
		if profile.ActiveConversation != "" {
			relayConversation(store, profile, m.Chat.ID, text)
			return
		}
		translateForUser(store, profile, m.Chat.ID, text)
		return
	}
	if m.Photo != nil || m.Document != nil || m.Voice != nil || m.Audio != nil || m.Video != nil || m.Animation != nil || m.Sticker != nil {
		kind := "وسائط"
		switch {
		case m.Photo != nil:
			kind = "صورة"
		case m.Document != nil:
			kind = "مستند"
		case m.Voice != nil:
			kind = "رسالة صوتية"
		case m.Audio != nil:
			kind = "ملف صوتي"
		case m.Video != nil:
			kind = "فيديو"
		case m.Animation != nil:
			kind = "GIF"
		case m.Sticker != nil:
			kind = "ملصق"
		}
		_ = sendMessage(m.Chat.ID, "استلمت "+kind+" بنجاح. دعم استخراج النص والترجمة لهذا النوع سيُفعّل ضمن محرك الوسائط؛ لم أترجمه بعد حتى لا أعطيك نتيجة وهمية.", nil)
	}
}

func showMainMenu(chatID int64) {
	kb := &InlineKeyboardMarkup{InlineKeyboard: [][]InlineButton{
		{{Text: "💬 محادثة فورية", CallbackData: "newchat", Style:"primary"}, {Text: "🌐 ترجمة نص", CallbackData: "translate_help", Style:"primary"}},
		{{Text: "🌍 لغة الترجمة", CallbackData: "language", Style:"primary"}, {Text: "📝 سجل الترجمات", CallbackData: "history", Style:"primary"}},
		{{Text: "📣 النشر التلقائي", CallbackData: "publish_menu", Style:"success"}},
		{{Text: "🧠 مساعد الكتابة", CallbackData: "writing_soon", Style:"primary"}, {Text: "🏢 مساحة الأعمال", CallbackData: "business_soon", Style:"primary"}},
		{{Text: "⚙️ الإعدادات", CallbackData: "settings", Style:"primary"}},
	}}
	_ = sendMessage(chatID, "<b>مرحباً بك في ViSora AI 🌍</b>\n\nتواصل مع العالم دون حواجز لغوية.\n\nأرسل أي نص لترجمته تلقائياً، أو أنشئ محادثة مع شخص يتحدث لغة أخرى.\n\nالأوامر: /newchat — /lang — /history", kb)
}

func handleCallback(cq *CallbackQuery) {
	if cq.Message == nil {
		answerCallback(cq.ID, "انتهت صلاحية الرسالة.")
		return
	}
	store := NewRedisStore()
	p, err := store.LoadProfile(cq.From.ID, cq.From.FirstName, cq.From.Username)
	if err != nil {
		answerCallback(cq.ID, "التخزين غير متاح حالياً.")
		return
	}
	switch {
	case strings.HasPrefix(cq.Data, "ct:"):
		handleChannelTranslation(cq, store, p)
	case cq.Message.Chat.Type == "private":
		_ = deleteMessage(cq.Message.Chat.ID,cq.Message.MessageID)
		handlePrivateMenu(cq,store,p)
	case cq.Data == "newchat":
		createConversation(store, p, cq.Message.Chat.ID)
	case cq.Data == "translate_help":
		_ = sendMessage(cq.Message.Chat.ID, "أرسل النص الذي تريد ترجمته، وسأكتشف لغته تلقائياً.", nil)
	case cq.Data == "language":
		showLanguageMenu(cq.Message.Chat.ID)
	case strings.HasPrefix(cq.Data, "lang:"):
		lang := strings.TrimPrefix(cq.Data, "lang:")
		if !isSupportedLanguage(lang) {
			answerCallback(cq.ID, "لغة غير مدعومة.")
			return
		}
		p.TargetLanguage = lang
		_ = store.SaveProfile(p)
		answerCallback(cq.ID, "تم حفظ اللغة: "+languageName(lang))
		_ = sendMessage(cq.Message.Chat.ID, "لغة الترجمة المستهدفة الآن: <b>"+html.EscapeString(languageName(lang))+"</b>", nil)
	case cq.Data == "history":
		showHistory(cq.Message.Chat.ID, p)
	case cq.Data == "settings":
		_ = sendMessage(cq.Message.Chat.ID, "<b>إعدادات ViSora</b>\nلغة الترجمة: "+html.EscapeString(languageName(p.TargetLanguage))+"\nحفظ السجل: "+strconv.FormatBool(p.SaveHistory)+"\n\nاستخدم /lang لتغيير اللغة و /clearhistory لحذف السجل.", nil)
	case cq.Data == "writing_soon" || cq.Data == "business_soon":
		answerCallback(cq.ID, "هذه الوحدة ضمن مراحل التطوير التالية.")
	default:
		answerCallback(cq.ID, "هذا الخيار غير متاح.")
	}
}

func handlePrivateMenu(cq *CallbackQuery,store *RedisStore,p *UserProfile){
 answerCallback(cq.ID,"")
 id:=cq.Message.Chat.ID
 switch {
 case cq.Data=="back:main": showMainMenu(id)
 case cq.Data=="publish_menu": publishMenu(id)
 case cq.Data=="pub:add": publishHelp(id,"add")
 case cq.Data=="pub:now": publishHelp(id,"now")
 case cq.Data=="pub:schedule": publishHelp(id,"schedule")
 case cq.Data=="pub:list": showUserChannels(id,store,cq.From.ID)
 case cq.Data=="pub:pending": showPending(id,store,cq.From.ID)
 case cq.Data=="language": showLanguageMenu(id)
 case strings.HasPrefix(cq.Data,"lang:"): lang:=strings.TrimPrefix(cq.Data,"lang:");if !isSupportedLanguage(lang){answerCallback(cq.ID,"لغة غير مدعومة.");return};p.TargetLanguage=lang;_=store.SaveProfile(p);answerCallback(cq.ID,"تم حفظ اللغة");_=sendMessage(id,"لغة الترجمة: <b>"+html.EscapeString(languageName(lang))+"</b>",autoBack())
 case cq.Data=="history": showHistory(id,p)
 case cq.Data=="settings": _=sendMessage(id,"<b>إعدادات ViSora</b>\nلغة الترجمة: "+html.EscapeString(languageName(p.TargetLanguage)),autoBack())
 case cq.Data=="translate_help": _=sendMessage(id,"أرسل النص الذي تريد ترجمته.",autoBack())
 case cq.Data=="newchat": createConversation(store,p,id)
 default: answerCallback(cq.ID,"هذا الخيار غير متاح.")
 }
}

func showLanguageMenu(chatID int64) {
	langs := [][]InlineButton{
		{{Text: "🇸🇦 العربية", Style:"primary", CallbackData: "lang:ar"}, {Text: "🇬🇧 English", CallbackData: "lang:en", Style:"primary"}},
		{{Text: "🇹🇷 Türkçe", CallbackData: "lang:tr", Style:"primary"}, {Text: "🇫🇷 Français", CallbackData: "lang:fr", Style:"primary"}},
		{{Text: "🇩🇪 Deutsch", CallbackData: "lang:de", Style:"primary"}, {Text: "🇪🇸 Español", CallbackData: "lang:es", Style:"primary"}},
		{{Text: "🇮🇹 Italiano", CallbackData: "lang:it", Style:"primary"}, {Text: "🇵🇹 Português", CallbackData: "lang:pt", Style:"primary"}},
		{{Text: "🇷🇺 Русский", CallbackData: "lang:ru", Style:"primary"}, {Text: "🇨🇳 中文", CallbackData: "lang:zh-CN", Style:"primary"}},
		{{Text: "🇯🇵 日本語", CallbackData: "lang:ja", Style:"primary"}, {Text: "🇰🇷 한국어", CallbackData: "lang:ko", Style:"primary"}},
		{{Text: "🇮🇳 हिन्दी", CallbackData: "lang:hi", Style:"primary"}, {Text: "🇮🇷 فارسی", CallbackData: "lang:fa", Style:"primary"}},
		{{Text: "🇵🇰 اردو", CallbackData: "lang:ur", Style:"primary"}, {Text: "🇮🇩 Indonesia", CallbackData: "lang:id", Style:"primary"}},
		{{Text: "🇹🇭 ไทย", CallbackData: "lang:th", Style:"primary"}, {Text: "🇻🇳 Tiếng Việt", CallbackData: "lang:vi", Style:"primary"}},
		{{Text: "🇳🇱 Nederlands", CallbackData: "lang:nl", Style:"primary"}, {Text: "🇵🇱 Polski", CallbackData: "lang:pl", Style:"primary"}},
		{{Text: "🇺🇦 Українська", CallbackData: "lang:uk", Style:"primary"}},
		{{Text:"↩️ رجوع",CallbackData:"back:main",Style:"danger"}},
	}
	_ = sendMessage(chatID, "اختر اللغة التي تريد استلام الترجمات بها:", &InlineKeyboardMarkup{InlineKeyboard: langs})
}

func translateForUser(store *RedisStore, p *UserProfile, chatID int64, text string) {
	src := detectLanguage(text)
	dst := p.TargetLanguage
	if dst == "" {
		dst = "ar"
	}
	if src == dst {
		if src == "ar" {
			dst = "en"
		} else {
			dst = "ar"
		}
	}
	translated, err := translateText(text, src, dst)
	if err != nil {
		_ = sendMessage(chatID, "⚠️ "+html.EscapeString(err.Error()), nil)
		return
	}
	response := fmt.Sprintf("🌐 <b>%s ← %s</b>\n\n%s\n\n<blockquote>%s</blockquote>", html.EscapeString(languageName(dst)), html.EscapeString(languageName(src)), html.EscapeString(translated), html.EscapeString(text))
	_ = sendMessage(chatID, response, nil)
	appendHistory(p, "translation", text, translated, src, dst)
	if err := store.SaveProfile(p); err != nil {
		log.Printf("save history: %v", err)
	}
}

func appendHistory(p *UserProfile, kind, original, translated, src, dst string) {
	if !p.SaveHistory {
		return
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	p.History = append(p.History, HistoryItem{ID: hex.EncodeToString(b[:]), Kind: kind, Original: original, Translated: translated, SourceLang: src, TargetLang: dst, CreatedAt: time.Now().UTC().Format(time.RFC3339)})
	if len(p.History) > 50 {
		p.History = append([]HistoryItem(nil), p.History[len(p.History)-50:]...)
	}
}

func showHistory(chatID int64, p *UserProfile) {
	if len(p.History) == 0 {
		_ = sendMessage(chatID, "لا يوجد سجل ترجمات بعد.", nil)
		return
	}
	start := len(p.History) - 5
	if start < 0 {
		start = 0
	}
	var b strings.Builder
	b.WriteString("<b>آخر الترجمات</b>\n\n")
	for i := len(p.History) - 1; i >= start; i-- {
		h := p.History[i]
		fmt.Fprintf(&b, "<b>%s ← %s</b>\n%s\n%s\n\n", html.EscapeString(languageName(h.TargetLang)), html.EscapeString(languageName(h.SourceLang)), html.EscapeString(truncateRunes(h.Original, 140)), html.EscapeString(truncateRunes(h.Translated, 180)))
	}
	_ = sendMessage(chatID, b.String(), autoBack())
}

func createConversation(store *RedisStore, p *UserProfile, chatID int64) {
	if !store.Ready() {
		_ = sendMessage(chatID, "لا يمكن إنشاء محادثة الآن لأن التخزين الدائم غير متاح. أعد المحاولة لاحقاً.", nil)
		return
	}
	code := randomCode(6)
	c := &Conversation{ID: code, CreatorID: p.TelegramID, Members: []int64{p.TelegramID}, Status: "active", CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	if err := store.SaveConversation(c); err != nil {
		_ = sendMessage(chatID, "تعذر إنشاء المحادثة.", nil)
		return
	}
	p.ActiveConversation = code
	if err := store.SaveProfile(p); err != nil {
		_ = sendMessage(chatID, "تعذر حفظ جلسة المحادثة.", nil)
		return
	}
	username := strings.TrimPrefix(os.Getenv("TELEGRAM_BOT_USERNAME"), "@")
	if username == "" {
		username = "Tubo8bot"
	}
	link := fmt.Sprintf("https://t.me/%s?start=c_%s", username, code)
	_ = sendMessage(chatID, "<b>تم إنشاء محادثتك بنجاح 💬</b>\n\nأرسل هذا الرابط للطرف الآخر:\n<code>"+link+"</code>\n\nعندما ينضم ويبدأ البوت، ستترجم الرسائل تلقائياً إلى لغة كل مشارك.\n\nإنهاء المحادثة: /endchat", nil)
}

func joinConversation(store *RedisStore, p *UserProfile, chatID int64, code string) {
	code = strings.ToUpper(strings.TrimSpace(code))
	c, ok, err := store.LoadConversation(code)
	if err != nil || !ok || c.Status != "active" {
		_ = sendMessage(chatID, "رابط أو رمز المحادثة غير صالح أو انتهت صلاحيته.", nil)
		return
	}
	found := false
	for _, id := range c.Members {
		if id == p.TelegramID {
			found = true
		}
	}
	if !found {
		if len(c.Members) >= 8 {
			_ = sendMessage(chatID, "وصلت المحادثة إلى الحد الأقصى للمشاركين.", nil)
			return
		}
		c.Members = append(c.Members, p.TelegramID)
		if err := store.SaveConversation(c); err != nil {
			_ = sendMessage(chatID, "تعذر الانضمام حالياً.", nil)
			return
		}
	}
	p.ActiveConversation = code
	if err := store.SaveProfile(p); err != nil {
		_ = sendMessage(chatID, "تعذر حفظ عضويتك.", nil)
		return
	}
	_ = sendMessage(chatID, "<b>انضممت إلى المحادثة بنجاح 🌍</b>\nأرسل رسالتك بلغتك وسيترجمها ViSora للمشاركين.\nإنهاء المحادثة: /endchat", nil)
	for _, id := range c.Members {
		if id != p.TelegramID {
			_ = sendMessage(id, "انضم مشارك جديد إلى محادثتك. يمكنكما البدء الآن.", nil)
		}
	}
}

func relayConversation(store *RedisStore, p *UserProfile, chatID int64, text string) {
	c, ok, err := store.LoadConversation(p.ActiveConversation)
	if err != nil || !ok || c.Status != "active" {
		p.ActiveConversation = ""
		_ = store.SaveProfile(p)
		_ = sendMessage(chatID, "انتهت المحادثة أو لم تعد متاحة. أرسل /newchat لإنشاء واحدة جديدة.", nil)
		return
	}
	src := detectLanguage(text)
	sent := 0
	for _, id := range c.Members {
		if id == p.TelegramID {
			continue
		}
		recipient, err := store.LoadProfile(id, "", "")
		if err != nil {
			log.Printf("load recipient: %v", err)
			continue
		}
		dst := recipient.TargetLanguage
		if dst == "" {
			dst = "ar"
		}
		if dst == src {
			if src == "ar" {
				dst = "en"
			} else {
				dst = "ar"
			}
		}
		translated, err := translateText(text, src, dst)
		if err != nil {
			_ = sendMessage(chatID, "تعذرت ترجمة الرسالة لأحد المشاركين. لم يتم إرسال نص غير مترجم.", nil)
			continue
		}
		name := p.FirstName
		if name == "" {
			name = "مشارك"
		}
		msg := fmt.Sprintf("💬 <b>%s</b> · %s\n\n%s\n\n<blockquote>%s</blockquote>", html.EscapeString(name), html.EscapeString(languageName(src)), html.EscapeString(translated), html.EscapeString(text))
		if err := sendMessage(id, msg, nil); err == nil {
			sent++
			appendHistory(recipient, "conversation", text, translated, src, dst)
			_ = store.SaveProfile(recipient)
		}
		appendHistory(p, "conversation", text, translated, src, dst)
	}
	_ = store.SaveProfile(p)
	if sent == 0 {
		_ = sendMessage(chatID, "لم أتمكن من إيصال الرسالة. تأكد أن المشاركين بدأوا البوت ولم يحظروه.", nil)
	}
}

func endConversation(store *RedisStore, p *UserProfile, chatID int64) {
	if p.ActiveConversation == "" {
		_ = sendMessage(chatID, "لا توجد محادثة نشطة.", nil)
		return
	}
	code := p.ActiveConversation
	p.ActiveConversation = ""
	_ = store.SaveProfile(p)
	c, ok, _ := store.LoadConversation(code)
	if ok {
		members := []int64{}
		for _, id := range c.Members {
			if id != p.TelegramID {
				members = append(members, id)
			}
		}
		c.Members = members
		if len(c.Members) == 0 {
			c.Status = "closed"
		}
		_ = store.SaveConversation(c)
	}
	_ = sendMessage(chatID, "تم إنهاء مشاركتك في المحادثة.", nil)
}

func randomCode(n int) string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)[:n]
	}
	for i := range b {
		b[i] = alphabet[int(raw[i])%len(alphabet)]
	}
	return string(b)
}

func isSupportedLanguage(lang string) bool {
	for _, v := range supportedLanguages {
		if v == lang {
			return true
		}
	}
	return false
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}


// handleWebhookSetup is a temporary, one-time bootstrap endpoint. It is protected
// by a high-entropy environment secret and a Redis one-time-use marker.
func handleCron(w http.ResponseWriter,r *http.Request){secret:=os.Getenv("CRON_SECRET");if secret==""||subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")),[]byte("Bearer "+secret))!=1{http.Error(w,"unauthorized",401);return};if e:=processScheduledPosts();e!=nil{log.Printf("cron: %v",e);http.Error(w,"cron failed",500);return};_,_=w.Write([]byte("scheduled posts checked"))}

func handleWebhookSetup(w http.ResponseWriter, r *http.Request) {
	expected := os.Getenv("WEBHOOK_SETUP_KEY")
	provided := r.URL.Query().Get("key")
	if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) != 1 {
		http.NotFound(w, r)
		return
	}
	store := NewRedisStore()
	if !store.Ready() {
		http.Error(w, "storage unavailable", http.StatusServiceUnavailable)
		return
	}
	var used bool
	found, err := store.Get("visora:v1:setup:webhook:used", &used)
	if err != nil {
		http.Error(w, "storage unavailable", http.StatusServiceUnavailable)
		return
	}
	if found && used {
		http.Error(w, "setup already completed", http.StatusGone)
		return
	}
	webhookURL := os.Getenv("WEBHOOK_URL")
	if !strings.HasPrefix(webhookURL, "https://") {
		http.Error(w, "webhook URL is not configured", http.StatusInternalServerError)
		return
	}
	payload := map[string]any{
		"url": webhookURL,
		"allowed_updates": []string{"message", "callback_query", "channel_post", "edited_channel_post"},
	}
	if secret := os.Getenv("TELEGRAM_WEBHOOK_SECRET"); secret != "" {
		payload["secret_token"] = secret
	}
	if err := callTelegram("setWebhook", payload, nil); err != nil {
		log.Printf("setWebhook failed: %v", err)
		http.Error(w, "Telegram webhook registration failed", http.StatusBadGateway)
		return
	}
	if err := store.Set("visora:v1:setup:webhook:used", true); err != nil {
		log.Printf("webhook setup marker failed: %v", err)
		http.Error(w, "webhook registered but setup marker failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true,"message":"Telegram webhook registered"}`))
}
