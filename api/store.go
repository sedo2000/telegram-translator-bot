package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type RedisStore struct {
	base string
	token string
	client *http.Client
}
func NewRedisStore() *RedisStore {
	return &RedisStore{base:strings.TrimRight(os.Getenv("UPSTASH_REDIS_REST_URL"),"/"), token:os.Getenv("UPSTASH_REDIS_REST_TOKEN"), client:&http.Client{Timeout:5*time.Second}}
}
func (s *RedisStore) Ready() bool { return s!=nil && s.base!="" && s.token!="" }
func (s *RedisStore) request(method,path string,body io.Reader) ([]byte,error) {
	if !s.Ready() { return nil,errors.New("persistent storage is not configured") }
	req,err:=http.NewRequest(method,s.base+path,body); if err!=nil{return nil,err}
	req.Header.Set("Authorization","Bearer "+s.token)
	if method==http.MethodPost { req.Header.Set("Content-Type","text/plain; charset=utf-8") }
	resp,err:=s.client.Do(req); if err!=nil{return nil,err}; defer resp.Body.Close()
	b,err:=io.ReadAll(io.LimitReader(resp.Body,2<<20)); if err!=nil{return nil,err}
	if resp.StatusCode<200 || resp.StatusCode>=300 { return nil,fmt.Errorf("storage returned HTTP %d",resp.StatusCode) }
	return b,nil
}
func (s *RedisStore) Get(key string,dst any)(bool,error){
	b,err:=s.request(http.MethodGet,"/get/"+url.PathEscape(key),nil); if err!=nil{return false,err}
	var env struct{Result *string `json:"result"`}; if err=json.Unmarshal(b,&env);err!=nil{return false,err}
	if env.Result==nil || *env.Result=="" {return false,nil}
	if err=json.Unmarshal([]byte(*env.Result),dst);err!=nil{return false,err}; return true,nil
}
func (s *RedisStore) Set(key string,value any)error{
	b,err:=json.Marshal(value);if err!=nil{return err}
	_,err=s.request(http.MethodPost,"/set/"+url.PathEscape(key),bytes.NewReader(b));return err
}
func userKey(id int64)string{return fmt.Sprintf("visora:v1:user:%d",id)}
func conversationKey(code string)string{return "visora:v1:conversation:"+code}
func (s *RedisStore) LoadProfile(id int64,firstName,username string)(*UserProfile,error){
	p:=&UserProfile{TelegramID:id,FirstName:firstName,Username:username,TargetLanguage:"ar",TranslationStyle:"natural",SaveHistory:true,CreatedAt:time.Now().UTC().Format(time.RFC3339),UpdatedAt:time.Now().UTC().Format(time.RFC3339)}
	if s.Ready(){if found,err:=s.Get(userKey(id),p);err!=nil{return nil,err}else if found{
		p.TelegramID=id;if firstName!=""{p.FirstName=firstName};if username!=""{p.Username=username}
		if p.TargetLanguage==""{p.TargetLanguage="ar"};if p.TranslationStyle==""{p.TranslationStyle="natural"};return p,nil
	}}
	return p,nil
}
func (s *RedisStore) SaveProfile(p *UserProfile)error{
	p.UpdatedAt=time.Now().UTC().Format(time.RFC3339);if !s.Ready(){return errors.New("persistent storage is not configured")};return s.Set(userKey(p.TelegramID),p)
}
func (s *RedisStore) SaveConversation(c *Conversation)error{
	if !s.Ready(){return errors.New("persistent storage is not configured")};return s.Set(conversationKey(c.ID),c)
}
func (s *RedisStore) LoadConversation(code string)(*Conversation,bool,error){
	var c Conversation;ok,err:=s.Get(conversationKey(code),&c);if err!=nil||!ok{return nil,ok,err};return &c,true,nil
}
