package handler

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const scheduledPostsKey = "visora:v1:publishing:queue"

type ScheduledPost struct {
	ID string `json:"id"`
	OwnerID int64 `json:"owner_id"`
	Channel string `json:"channel"`
	Text string `json:"text"`
	PublishAt int64 `json:"publish_at"`
	CreatedAt int64 `json:"created_at"`
}

func handlePublishingCommand(store *RedisStore, p *UserProfile, chatID int64, command, args string) bool {
	switch command {
	case "/addchannel":
		channel := strings.TrimSpace(args)
		if channel == "" { _ = sendMessage(chatID, "أرسل معرف القناة هكذا: <code>/addchannel @channel</code>\nيجب أن يكون البوت مشرفاً مع صلاحية النشر.", nil); return true }
		if !strings.HasPrefix(channel, "@") && !strings.HasPrefix(channel, "-100") { _ = sendMessage(chatID, "استخدم @username للقناة العامة أو رقم القناة الذي يبدأ بـ -100.", nil); return true }
		var ch Chat
		if err := callTelegram("getChat", map[string]any{"chat_id":channel}, &ch); err != nil { _ = sendMessage(chatID, "لم أتمكن من الوصول إلى القناة. تأكد من المعرف وأن البوت مضاف إليها.", nil); return true }
		var me TelegramUser
		if err := callTelegram("getMe", map[string]any{}, &me); err != nil { _ = sendMessage(chatID, "تعذر التحقق من صلاحيات البوت حالياً.", nil); return true }
		var member struct { Status string `json:"status"`; CanPostMessages bool `json:"can_post_messages"` }
		if err := callTelegram("getChatMember", map[string]any{"chat_id":ch.ID,"user_id":me.ID}, &member); err != nil || (member.Status != "administrator" && member.Status != "creator") || (member.Status == "administrator" && !member.CanPostMessages) { _ = sendMessage(chatID, "البوت ليس مشرفاً بصلاحية نشر الرسائل في هذه القناة. امنحه الصلاحية ثم أعد المحاولة.", nil); return true }
		id := strconv.FormatInt(ch.ID,10)
		channelKey := id
		if ch.Username != "" { channelKey = "@"+ch.Username }
		for _, saved := range p.Channels { if saved == channelKey { _ = sendMessage(chatID, "هذه القناة مضافة مسبقاً ✅", nil); return true } }
		p.Channels = append(p.Channels,channelKey)
		if err := store.SaveProfile(p); err != nil { _ = sendMessage(chatID, "تعذر حفظ القناة. حاول مجدداً.", nil); return true }
		title := ch.Title; if title == "" { title = channel }
		_ = sendMessage(chatID, "تم ربط القناة <b>"+html.EscapeString(title)+"</b> بنجاح ✅\nيمكنك الآن استخدام /publish أو /schedule.", nil)
		return true
	case "/channels":
		if len(p.Channels)==0 { _ = sendMessage(chatID, "لا توجد قنوات مرتبطة بعد. أضف قناة باستخدام /addchannel @channel", nil); return true }
		var b strings.Builder; b.WriteString("<b>قنواتك المرتبطة:</b>\n")
		for i,c := range p.Channels { fmt.Fprintf(&b,"%d. <code>%s</code>\n",i+1,html.EscapeString(c)) }
		b.WriteString("\nلحذف قناة، استخدم /removechannel ثم رقمها.")
		_ = sendMessage(chatID,b.String(),nil); return true
	case "/removechannel":
		n,err:=strconv.Atoi(strings.TrimSpace(args)); if err!=nil || n<1 || n>len(p.Channels) { _ = sendMessage(chatID,"استخدم /removechannel متبوعاً برقم القناة من /channels.",nil); return true }
		removed:=p.Channels[n-1]; p.Channels=append(p.Channels[:n-1],p.Channels[n:]...)
		if err:=store.SaveProfile(p); err!=nil { _ = sendMessage(chatID,"تعذر تحديث قائمة القنوات.",nil) } else { _ = sendMessage(chatID,"تم فصل القناة <code>"+html.EscapeString(removed)+"</code>.",nil) }; return true
	case "/publish":
		parts:=strings.SplitN(args,"|",2); if len(parts)!=2 { _ = sendMessage(chatID,"الصيغة: <code>/publish @channel | نص المنشور</code>",nil); return true }
		channel:=strings.TrimSpace(parts[0]); body:=strings.TrimSpace(parts[1])
		if body=="" || !ownsChannel(p,channel) { _ = sendMessage(chatID,"اختر قناة مرتبطة بك من /channels واكتب نص المنشور بعد علامة |.",nil); return true }
		if err:=publishText(channel,body); err!=nil { _ = sendMessage(chatID,"فشل النشر: "+html.EscapeString(err.Error()),nil) } else { _ = sendMessage(chatID,"تم نشر المنشور في القناة بنجاح ✅",nil) }; return true
	case "/schedule":
		parts:=strings.SplitN(args,"|",3); if len(parts)!=3 { _ = sendMessage(chatID,"الصيغة: <code>/schedule @channel | 2026-12-25 18:30 | نص المنشور</code>\nالتوقيت بتوقيت بغداد. على خطة Vercel Hobby يتم فحص الجدولة يومياً قرابة 03:00 فجراً بتوقيت بغداد؛ النشر بالدقيقة يتطلب خطة Vercel Pro.",nil); return true }
		channel:=strings.TrimSpace(parts[0]); body:=strings.TrimSpace(parts[2])
		if !ownsChannel(p,channel) || body=="" { _ = sendMessage(chatID,"القناة غير مرتبطة بك أو نص المنشور فارغ. راجع /channels.",nil); return true }
		loc:=time.FixedZone("Asia/Baghdad",3*60*60)
		when,err:=time.ParseInLocation("2006-01-02 15:04",strings.TrimSpace(parts[1]),loc)
		if err!=nil || !when.After(time.Now()) { _ = sendMessage(chatID,"تاريخ غير صحيح أو وقت مضى. استخدم YYYY-MM-DD HH:MM بتوقيت بغداد.",nil); return true }
		queue,err:=loadScheduledPosts(store); if err!=nil { _ = sendMessage(chatID,"تعذر الوصول إلى قائمة الجدولة حالياً.",nil); return true }
		if len(queue)>=500 { _ = sendMessage(chatID,"قائمة الجدولة ممتلئة حالياً.",nil); return true }
		post:=ScheduledPost{ID:randomCode(8),OwnerID:p.TelegramID,Channel:channel,Text:body,PublishAt:when.Unix(),CreatedAt:time.Now().Unix()}
		queue=append(queue,post)
		if err:=store.Set(scheduledPostsKey,queue); err!=nil { _ = sendMessage(chatID,"تعذر حفظ المنشور المجدول.",nil); return true }
		_ = sendMessage(chatID,"تمت جدولة المنشور ✅\nالموعد: <b>"+when.Format("2006-01-02 15:04")+"</b> بتوقيت بغداد\nرقم المنشور: <code>"+post.ID+"</code>",nil); return true
	case "/pendingposts":
		queue,err:=loadScheduledPosts(store); if err!=nil { _ = sendMessage(chatID,"تعذر قراءة المنشورات المجدولة.",nil); return true }
		var b strings.Builder; count:=0
		for _,post:=range queue { if post.OwnerID==p.TelegramID { count++; fmt.Fprintf(&b,"• <code>%s</code> — %s\n%s\n",post.ID,time.Unix(post.PublishAt,0).In(time.FixedZone("Asia/Baghdad",3*3600)).Format("2006-01-02 15:04"),html.EscapeString(truncateRunes(post.Text,100))) } }
		if count==0 { _ = sendMessage(chatID,"لا توجد منشورات مجدولة حالياً.",nil) } else { _ = sendMessage(chatID,"<b>منشوراتك المجدولة:</b>\n"+b.String()+"\nلإلغاء منشور: /cancelpost ID",nil) }; return true
	case "/cancelpost":
		id:=strings.TrimSpace(args); queue,err:=loadScheduledPosts(store); if err!=nil { _ = sendMessage(chatID,"تعذر قراءة قائمة الجدولة.",nil); return true }
		out:=queue[:0]; removed:=false
		for _,post:=range queue { if post.ID==id && post.OwnerID==p.TelegramID { removed=true; continue }; out=append(out,post) }
		if !removed { _ = sendMessage(chatID,"لم أعثر على منشور بهذا الرقم ضمن منشوراتك.",nil); return true }
		if err:=store.Set(scheduledPostsKey,out); err!=nil { _ = sendMessage(chatID,"تعذر إلغاء المنشور.",nil) } else { _ = sendMessage(chatID,"تم إلغاء المنشور المجدول.",nil) }; return true
	}
	return false
}

func ownsChannel(p *UserProfile, channel string) bool {
	for _,id:=range p.Channels { if id==channel { return true } }
	return false
}
func publishText(channel, body string) error {
	return callTelegram("sendMessage",map[string]any{"chat_id":channel,"text":body,"disable_web_page_preview":false},nil)
}
func loadScheduledPosts(store *RedisStore) ([]ScheduledPost,error) {
	var posts []ScheduledPost
	found,err:=store.Get(scheduledPostsKey,&posts); if err!=nil { return nil,err }; if !found || posts==nil { posts=[]ScheduledPost{} }; return posts,nil
}

func handleCron(w http.ResponseWriter,r *http.Request) {
	secret:=os.Getenv("CRON_SECRET")
	if secret=="" { secret=os.Getenv("TELEGRAM_WEBHOOK_SECRET") }
	if secret=="" || r.Header.Get("Authorization")!="Bearer "+secret { http.Error(w,"unauthorized",http.StatusUnauthorized); return }
	store:=NewRedisStore(); queue,err:=loadScheduledPosts(store)
	if err!=nil { http.Error(w,"storage unavailable",http.StatusServiceUnavailable); return }
	now:=time.Now().Unix(); remaining:=make([]ScheduledPost,0,len(queue)); sent:=0; failed:=0
	for _,post:=range queue {
		if post.PublishAt>now { remaining=append(remaining,post); continue }
		if err:=publishText(post.Channel,post.Text); err!=nil { failed++; if now-post.PublishAt<24*3600 { remaining=append(remaining,post) }; continue }
		sent++
	}
	if err:=store.Set(scheduledPostsKey,remaining); err!=nil { http.Error(w,"queue update failed",http.StatusInternalServerError); return }
	w.Header().Set("Content-Type","application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok":true,"published":sent,"retrying":failed,"remaining":len(remaining)})
}
