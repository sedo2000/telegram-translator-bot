package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)
var telegramHTTP=&http.Client{Timeout:12*time.Second}
type telegramEnvelope struct{OK bool `json:"ok"`;Description string `json:"description"`;Result json.RawMessage `json:"result"`}
func callTelegram(method string,payload any,result any)error{
	token:=os.Getenv("TELEGRAM_BOT_TOKEN");if token==""{return errors.New("TELEGRAM_BOT_TOKEN is not configured")}
	b,err:=json.Marshal(payload);if err!=nil{return err}
	req,err:=http.NewRequest(http.MethodPost,"https://api.telegram.org/bot"+token+"/"+method,bytes.NewReader(b));if err!=nil{return err}
	req.Header.Set("Content-Type","application/json");resp,err:=telegramHTTP.Do(req);if err!=nil{return err};defer resp.Body.Close()
	body,err:=io.ReadAll(io.LimitReader(resp.Body,4<<20));if err!=nil{return err}
	var env telegramEnvelope;if err=json.Unmarshal(body,&env);err!=nil{return fmt.Errorf("telegram response parse: %w",err)}
	if resp.StatusCode!=http.StatusOK||!env.OK{return fmt.Errorf("telegram API %s: %s",method,env.Description)}
	if result!=nil&&len(env.Result)>0{return json.Unmarshal(env.Result,result)};return nil
}
func sendMessage(chatID int64,text string,keyboard *InlineKeyboardMarkup)error{
	payload:=map[string]any{"chat_id":chatID,"text":text,"parse_mode":"HTML","disable_web_page_preview":true}
	if keyboard!=nil{payload["reply_markup"]=keyboard};return callTelegram("sendMessage",payload,nil)
}
func answerCallback(id,text string){_=callTelegram("answerCallbackQuery",map[string]any{"callback_query_id":id,"text":strings.TrimSpace(text),"show_alert":false},nil)}
func deleteMessage(chatID int64,messageID int)error{return callTelegram("deleteMessage",map[string]any{"chat_id":chatID,"message_id":messageID},nil)}

func editMessageReplyMarkup(chatID int64, messageID int, keyboard *InlineKeyboardMarkup) error {
	return callTelegram("editMessageReplyMarkup", map[string]any{"chat_id": chatID, "message_id": messageID, "reply_markup": keyboard}, nil)
}
