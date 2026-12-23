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
type ScheduledPost struct { ID string `json:"id"`; OwnerID int64 `json:"owner_id"`; Channel string `json:"channel"`; Text string `json:"text"`; PublishAt int64 `json:"publish_at"`; CreatedAt int64 `json:"created_at"` }
type ChannelEvent struct { MessageID int `json:"message_id"`; Text string `json:"text"`; Date int64 `json:"date"` }

func publishButton(text,data,style string) InlineButton { return InlineButton{Text:text,CallbackData:data,Style:style} }
func showPublishingMenu(chatID int64) {
 kb:=&InlineKeyboardMarkup{InlineKeyboard:[][]InlineButton{
  {publishButton("➕ إضافة قناة","pub:add","success"),publishButton("📋 قنواتي","pub:channels","primary")},
  {publishButton("🚀 نشر الآن","pub:publish","success"),publishButton("🗓 جدولة منشور","pub:schedule","primary")},
  {publishButton("⏳ المنشورات المجدولة","pub:pending","primary")},
  {publishButton("📌 تثبيت رسالة","pub:pin","success"),publishButton("📍 إلغاء التثبيت","pub:unpin","primary")},
  {publishButton("🗑 حذف رسالة","pub:delete","danger"),publishButton("🕘 آخر أحداث القناة","pub:events","primary")},
 }}
 _=sendMessage(chatID,"<b>📣 إدارة النشر والقنوات</b>\nاختر العملية المطلوبة:",kb)
}
func channelKeyboard(p *UserProfile, action string) *InlineKeyboardMarkup {
 rows:=[][]InlineButton{}
 for i,ch:=range p.Channels { rows=append(rows,[]InlineButton{publishButton(ch,fmt.Sprintf("pub:channel:%s:%d",action,i),"primary")}) }
 rows=append(rows,[]InlineButton{publishButton("⬅️ رجوع","pub:menu","danger")})
 return &InlineKeyboardMarkup{InlineKeyboard:rows}
}
func askPending(store *RedisStore,p *UserProfile,chatID int64,action,prompt string) {
 p.PendingAction=action; p.DraftChannel=""; p.DraftText=""
 if err:=store.SaveProfile(p); err!=nil { _=sendMessage(chatID,"تعذر حفظ العملية. حاول مجدداً.",nil); return }
 _=sendMessage(chatID,prompt,nil)
}
func handlePublishingCallback(store *RedisStore,p *UserProfile,cq *CallbackQuery) bool {
 data:=cq.Data; chatID:=cq.Message.Chat.ID
 switch {
 case data=="publish_menu" || data=="pub:menu": showPublishingMenu(chatID); return true
 case data=="pub:add": askPending(store,p,chatID,"add_channel","أرسل معرف القناة مثل @mychannel. يجب أن يكون البوت مشرفاً بصلاحية النشر."); return true
 case data=="pub:channels":
  if len(p.Channels)==0 { _=sendMessage(chatID,"لا توجد قنوات مرتبطة. اضغط إضافة قناة أولاً.",nil) } else { _=sendMessage(chatID,"<b>قنواتك المرتبطة:</b>",channelKeyboard(p,"info")) }; return true
 case data=="pub:publish" || data=="pub:schedule" || data=="pub:pin" || data=="pub:unpin" || data=="pub:delete" || data=="pub:events":
  if len(p.Channels)==0 { _=sendMessage(chatID,"أضف قناة أولاً من زر «إضافة قناة».",nil); return true }
  action:=strings.TrimPrefix(data,"pub:")
  labels:=map[string]string{"publish":"اختر القناة التي تريد النشر فيها:","schedule":"اختر القناة لجدولة منشور:","pin":"اختر القناة لتثبيت رسالة فيها:","unpin":"اختر القناة لإلغاء تثبيت رسالة:","delete":"اختر القناة لحذف رسالة منها:","events":"اختر القناة لعرض آخر الأحداث المسجلة:"}
  _=sendMessage(chatID,labels[action],channelKeyboard(p,action)); return true
 case strings.HasPrefix(data,"pub:channel:"):
  parts:=strings.Split(data,":"); if len(parts)!=4 { answerCallback(cq.ID,"طلب غير صالح"); return true }
  action:=parts[2]; idx,err:=strconv.Atoi(parts[3]); if err!=nil||idx<0||idx>=len(p.Channels){answerCallback(cq.ID,"القناة غير موجودة");return true}
  channel:=p.Channels[idx]
  switch action {
  case "info": _=sendMessage(chatID,"القناة المرتبطة: <code>"+html.EscapeString(channel)+"</code>",nil)
  case "publish": p.PendingAction="publish_text"; p.DraftChannel=channel; p.DraftText=""; _=store.SaveProfile(p); _=sendMessage(chatID,"أرسل نص المنشور. بعد ذلك يمكنك تنسيقه ثم الضغط على نشر.",nil)
  case "schedule": p.PendingAction="schedule_text"; p.DraftChannel=channel; p.DraftText=""; _=store.SaveProfile(p); _=sendMessage(chatID,"أرسل نص المنشور أولاً، ثم اختر التنسيق والموعد.",nil)
  case "pin","unpin","delete": p.PendingAction=action+"_message"; p.DraftChannel=channel; _=store.SaveProfile(p); _=sendMessage(chatID,"أرسل رقم الرسالة (Message ID) داخل القناة لتنفيذ العملية.",nil)
  case "events": showChannelEvents(store,chatID,channel)
  }
  return true
 case strings.HasPrefix(data,"pub:fmt:"):
  action:=strings.TrimPrefix(data,"pub:fmt:")
  switch action {
  case "bold": p.DraftText="<b>"+p.DraftText+"</b>"
  case "italic": p.DraftText="<i>"+p.DraftText+"</i>"
  case "quote": p.DraftText="<blockquote>"+p.DraftText+"</blockquote>"
  case "spoiler": p.DraftText="<tg-spoiler>"+p.DraftText+"</tg-spoiler>"
  case "plain": p.DraftText=html.EscapeString(stripHTML(p.DraftText))
  }
  _=store.SaveProfile(p); showDraftPreview(chatID,p); return true
 case data=="pub:send":
  if p.DraftChannel==""||p.DraftText=="" { answerCallback(cq.ID,"لا يوجد منشور جاهز"); return true }
  if err:=publishText(p.DraftChannel,p.DraftText); err!=nil { _=sendMessage(chatID,"تعذر النشر: "+html.EscapeString(err.Error()),nil) } else { _=sendMessage(chatID,"تم نشر المنشور بنجاح ✅",nil); clearDraft(store,p) }; return true
 case data=="pub:schedule_confirm":
  p.PendingAction="schedule_time"; _=store.SaveProfile(p); _=sendMessage(chatID,"أرسل موعد النشر بتوقيت بغداد بهذا الشكل: <code>2026-12-25 18:30</code>",nil); return true
 case data=="pub:pending":
  showPendingPosts(store,p,chatID); return true
 case data=="pub:cancel":
  clearDraft(store,p); _=sendMessage(chatID,"تم إلغاء العملية.",nil); showPublishingMenu(chatID); return true
 }
 return false
}
func handlePublishingInput(store *RedisStore,p *UserProfile,chatID int64,input string) {
 switch p.PendingAction {
 case "add_channel":
  channel:=strings.TrimSpace(input); if !strings.HasPrefix(channel,"@")&&!strings.HasPrefix(channel,"-100"){_=sendMessage(chatID,"معرف القناة غير صحيح. أرسل @channel أو رقم -100…",nil);return}
  var ch Chat; if err:=callTelegram("getChat",map[string]any{"chat_id":channel},&ch);err!=nil{_=sendMessage(chatID,"لم أستطع الوصول للقناة. تأكد من المعرف وأن البوت عضو فيها.",nil);return}
  var me TelegramUser; if err:=callTelegram("getMe",map[string]any{},&me);err!=nil{_=sendMessage(chatID,"تعذر التحقق من البوت.",nil);return}
  var member struct{Status string `json:"status"`;CanPostMessages bool `json:"can_post_messages"`}
  if err:=callTelegram("getChatMember",map[string]any{"chat_id":ch.ID,"user_id":me.ID},&member);err!=nil||(member.Status!="administrator"&&member.Status!="creator")||(member.Status=="administrator"&&!member.CanPostMessages){_=sendMessage(chatID,"يجب ترقية البوت إلى مشرف مع صلاحية نشر الرسائل.",nil);return}
  key:=strconv.FormatInt(ch.ID,10); if ch.Username!=""{key="@"+ch.Username}
  if !ownsChannel(p,key){p.Channels=append(p.Channels,key)}
  p.PendingAction=""; _=store.SaveProfile(p); _=sendMessage(chatID,"تم ربط القناة <b>"+html.EscapeString(ch.Title)+"</b> بنجاح ✅",nil); showPublishingMenu(chatID)
 case "publish_text","schedule_text":
  if strings.TrimSpace(input)==""{_=sendMessage(chatID,"النص فارغ. أرسل نص المنشور.",nil);return}
  p.DraftText=html.EscapeString(input); if p.PendingAction=="publish_text"{p.PendingAction="draft_publish"}else{p.PendingAction="draft_schedule"}
  _=store.SaveProfile(p); showDraftPreview(chatID,p)
 case "schedule_time":
  loc:=time.FixedZone("Asia/Baghdad",3*3600); when,err:=time.ParseInLocation("2006-01-02 15:04",strings.TrimSpace(input),loc)
  if err!=nil||!when.After(time.Now()){_=sendMessage(chatID,"الوقت غير صحيح أو مضى. أرسل YYYY-MM-DD HH:MM بتوقيت بغداد.",nil);return}
  q,err:=loadScheduledPosts(store);if err!=nil{_=sendMessage(chatID,"تعذر حفظ الجدولة.",nil);return}
  q=append(q,ScheduledPost{ID:randomCode(8),OwnerID:p.TelegramID,Channel:p.DraftChannel,Text:p.DraftText,PublishAt:when.Unix(),CreatedAt:time.Now().Unix()})
  if err=store.Set(scheduledPostsKey,q);err!=nil{_=sendMessage(chatID,"تعذر حفظ الجدولة.",nil);return}
  _=sendMessage(chatID,"تمت جدولة المنشور ✅\n"+when.Format("2006-01-02 15:04")+" بتوقيت بغداد",nil);clearDraft(store,p);showPublishingMenu(chatID)
 case "pin_message","unpin_message","delete_message":
  id,err:=strconv.Atoi(strings.TrimSpace(input));if err!=nil||id<=0{_=sendMessage(chatID,"أرسل رقم الرسالة فقط.",nil);return}
  method:="pinChatMessage";if p.PendingAction=="unpin_message"{method="unpinChatMessage"};if p.PendingAction=="delete_message"{method="deleteMessage"}
  args:=map[string]any{"chat_id":p.DraftChannel,"message_id":id};if method=="pinChatMessage"{args["disable_notification"]=false}
  if err:=callTelegram(method,args,nil);err!=nil{_=sendMessage(chatID,"تعذر تنفيذ العملية: "+html.EscapeString(err.Error()),nil)}else{_=sendMessage(chatID,"تم تنفيذ العملية بنجاح ✅",nil)}
  clearDraft(store,p);showPublishingMenu(chatID)
 }
}
func showDraftPreview(chatID int64,p *UserProfile) {
 kb:=&InlineKeyboardMarkup{InlineKeyboard:[][]InlineButton{
  {publishButton("B غامق","pub:fmt:bold","primary"),publishButton("I مائل","pub:fmt:italic","primary")},
  {publishButton("❝ اقتباس","pub:fmt:quote","success"),publishButton("🙈 تشويش","pub:fmt:spoiler","success")},
  {publishButton("إزالة التنسيق","pub:fmt:plain","danger")},
  {publishButton("🚀 نشر الآن","pub:send","success"),publishButton("🗓 تحديد الموعد","pub:schedule_confirm","primary")},
  {publishButton("إلغاء","pub:cancel","danger")},
 }}
 _=sendMessage(chatID,"<b>معاينة المنشور</b>\n\n"+p.DraftText,kb)
}
func stripHTML(s string) string { r:=strings.NewReplacer("<b>","","</b>","","<i>","","</i>","","<blockquote>","","</blockquote>","","<tg-spoiler>","","</tg-spoiler>","");return r.Replace(s) }
func clearDraft(store *RedisStore,p *UserProfile){p.PendingAction="";p.DraftChannel="";p.DraftText="";_=store.SaveProfile(p)}
func showPendingPosts(store *RedisStore,p *UserProfile,chatID int64){
 q,err:=loadScheduledPosts(store);if err!=nil{_=sendMessage(chatID,"تعذر قراءة الجدولة.",nil);return}
 rows:=[][]InlineButton{};for _,post:=range q{if post.OwnerID==p.TelegramID{rows=append(rows,[]InlineButton{publishButton("❌ إلغاء "+post.ID,"pub:cancelpost:"+post.ID,"danger")})}}
 var b strings.Builder;for _,post:=range q{if post.OwnerID==p.TelegramID{fmt.Fprintf(&b,"• %s — %s\n",html.EscapeString(post.Channel),time.Unix(post.PublishAt,0).In(time.FixedZone("Asia/Baghdad",3*3600)).Format("2006-01-02 15:04"))}}
 if b.Len()==0{_=sendMessage(chatID,"لا توجد منشورات مجدولة.",nil);return};rows=append(rows,[]InlineButton{publishButton("⬅️ رجوع","pub:menu","primary")});_=sendMessage(chatID,"<b>منشوراتك المجدولة</b>\n"+b.String(),&InlineKeyboardMarkup{InlineKeyboard:rows})
}
func handlePublishingCancelCallback(store *RedisStore,p *UserProfile,cq *CallbackQuery) bool{
 if !strings.HasPrefix(cq.Data,"pub:cancelpost:"){return false};id:=strings.TrimPrefix(cq.Data,"pub:cancelpost:");q,err:=loadScheduledPosts(store);if err!=nil{answerCallback(cq.ID,"تعذر قراءة الجدولة");return true}
 out:=q[:0];removed:=false;for _,post:=range q{if post.ID==id&&post.OwnerID==p.TelegramID{removed=true;continue};out=append(out,post)}
 if removed{_=store.Set(scheduledPostsKey,out);_=sendMessage(cq.Message.Chat.ID,"تم إلغاء المنشور المجدول.",nil)}else{answerCallback(cq.ID,"المنشور غير موجود")};return true
}
func ownsChannel(p *UserProfile,channel string)bool{for _,id:=range p.Channels{if id==channel{return true}};return false}
func publishText(channel,body string)error{return callTelegram("sendMessage",map[string]any{"chat_id":channel,"text":body,"parse_mode":"HTML","disable_web_page_preview":false},nil)}
func loadScheduledPosts(store *RedisStore)([]ScheduledPost,error){var posts []ScheduledPost;found,err:=store.Get(scheduledPostsKey,&posts);if err!=nil{return nil,err};if !found||posts==nil{posts=[]ScheduledPost{}};return posts,nil}
func recordChannelPost(m *Message){
 store:=NewRedisStore();if !store.Ready(){return};key:="visora:v1:channel:events:"+strconv.FormatInt(m.Chat.ID,10)
 var events []ChannelEvent;_,_ = store.Get(key,&events);text:=m.Text;if text==""{text=m.Caption};if text==""{text="[رسالة وسائط]"}
 events=append(events,ChannelEvent{MessageID:m.MessageID,Text:truncateRunes(text,240),Date:time.Now().Unix()});if len(events)>20{events=events[len(events)-20:]};_=store.Set(key,events)
}
func showChannelEvents(store *RedisStore,chatID int64,channel string){
 var ch Chat;if err:=callTelegram("getChat",map[string]any{"chat_id":channel},&ch);err!=nil{_=sendMessage(chatID,"تعذر الوصول للقناة.",nil);return}
 key:="visora:v1:channel:events:"+strconv.FormatInt(ch.ID,10);var events []ChannelEvent;found,err:=store.Get(key,&events);if err!=nil||!found||len(events)==0{_=sendMessage(chatID,"لا توجد أحداث مسجلة بعد. يستطيع البوت تسجيل المنشورات الجديدة بعد تفعيل تحديثات القناة.",nil);return}
 var b strings.Builder;b.WriteString("<b>آخر المنشورات التي رصدها البوت:</b>\n")
 for i:=len(events)-1;i>=0;i--{fmt.Fprintf(&b,"• <code>%d</code> — %s\n%s\n",events[i].MessageID,time.Unix(events[i].Date,0).Format("2006-01-02 15:04"),html.EscapeString(events[i].Text))}
 _=sendMessage(chatID,b.String(),nil)
}
func handleCron(w http.ResponseWriter,r *http.Request){
 secret:=os.Getenv("CRON_SECRET");if secret==""{secret=os.Getenv("TELEGRAM_WEBHOOK_SECRET")};if secret==""||r.Header.Get("Authorization")!="Bearer "+secret{http.Error(w,"unauthorized",http.StatusUnauthorized);return}
 store:=NewRedisStore();q,err:=loadScheduledPosts(store);if err!=nil{http.Error(w,"storage unavailable",http.StatusServiceUnavailable);return}
 now:=time.Now().Unix();remaining:=make([]ScheduledPost,0,len(q));sent,failed:=0,0
 for _,post:=range q{if post.PublishAt>now{remaining=append(remaining,post);continue};if err:=publishText(post.Channel,post.Text);err!=nil{failed++;if now-post.PublishAt<24*3600{remaining=append(remaining,post)};continue};sent++}
 if err:=store.Set(scheduledPostsKey,remaining);err!=nil{http.Error(w,"queue update failed",http.StatusInternalServerError);return};w.Header().Set("Content-Type","application/json");_=json.NewEncoder(w).Encode(map[string]any{"ok":true,"published":sent,"retrying":failed,"remaining":len(remaining)})
}
