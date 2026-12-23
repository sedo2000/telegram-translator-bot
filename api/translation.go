package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)
var translationHTTP=&http.Client{Timeout:12*time.Second}
var supportedLanguages=[]string{"ar","en","tr","fr","de","es","it","pt","ru","zh-CN","ja","ko","hi","fa","ur","id","th","vi","nl","pl","uk"}
func detectLanguage(text string)string{
	lower:=strings.ToLower(text)
	for _,word:=range []string{"merhaba","nasılsın","tesekkur","teşekkür","günaydın","lütfen","evet","hayır"}{if strings.Contains(lower,word){return "tr"}}
	counts:=map[string]int{}
	for _,r:=range text{switch{
	case r>=0x0600&&r<=0x06FF:counts["ar"]++
	case r>=0x4E00&&r<=0x9FFF:counts["zh-CN"]++
	case r>=0x3040&&r<=0x30FF:counts["ja"]++
	case r>=0xAC00&&r<=0xD7AF:counts["ko"]++
	case r>=0x0400&&r<=0x04FF:counts["ru"]++
	case r>=0x0590&&r<=0x05FF:counts["he"]++
	case r>=0x0900&&r<=0x097F:counts["hi"]++
	case r>=0x0E00&&r<=0x0E7F:counts["th"]++
	case r>=0x0041&&r<=0x024F:if strings.ContainsRune("ıİşŞğĞçÇ",r){counts["tr"]++}else if unicode.IsLetter(r){counts["latin"]++}
	}}
	best,n:="en",0;for lang,count:=range counts{if count>n{best,n=lang,count}};if best=="latin"{return "en"};return best
}
func languageName(code string)string{
	names:=map[string]string{"ar":"العربية","en":"الإنجليزية","tr":"التركية","fr":"الفرنسية","de":"الألمانية","es":"الإسبانية","it":"الإيطالية","pt":"البرتغالية","ru":"الروسية","zh-CN":"الصينية","ja":"اليابانية","ko":"الكورية","hi":"الهندية","fa":"الفارسية","ur":"الأردية","id":"الإندونيسية","th":"التايلاندية","vi":"الفيتنامية","nl":"الهولندية","pl":"البولندية","uk":"الأوكرانية","he":"العبرية"}
	if v,ok:=names[code];ok{return v};return code
}
func translateText(text,source,target string)(string,error){
	text=strings.TrimSpace(text);if text==""{return "",fmt.Errorf("empty text")};if source==target{return text,nil}
	if len([]rune(text))>4500{return "",fmt.Errorf("النص طويل جداً؛ أرسل مقطعاً أقصر حالياً")}
	if translated,err:=translateGoogle(text,source,target);err==nil&&translated!=""{return translated,nil}
	if translated,err:=translateMyMemory(text,source,target);err==nil&&translated!=""{return translated,nil}
	return "",fmt.Errorf("تعذرت الترجمة حالياً؛ حاول مجدداً بعد قليل")
}
func translateGoogle(text,source,target string)(string,error){
	q:=url.Values{};q.Set("client","gtx");q.Set("sl",source);q.Set("tl",target);q.Set("dt","t");q.Set("q",text)
	req,err:=http.NewRequest(http.MethodGet,"https://translate.googleapis.com/translate_a/single?"+q.Encode(),nil);if err!=nil{return "",err}
	resp,err:=translationHTTP.Do(req);if err!=nil{return "",err};defer resp.Body.Close()
	body,err:=io.ReadAll(io.LimitReader(resp.Body,2<<20));if err!=nil||resp.StatusCode!=200{return "",fmt.Errorf("google translate unavailable")}
	var raw []any;if err=json.Unmarshal(body,&raw);err!=nil||len(raw)==0{return "",fmt.Errorf("invalid translation response")}
	segments,ok:=raw[0].([]any);if !ok{return "",fmt.Errorf("invalid translation segments")}
	var out strings.Builder;for _,segment:=range segments{parts,ok:=segment.([]any);if !ok||len(parts)==0{continue};if piece,ok:=parts[0].(string);ok{out.WriteString(piece)}}
	return strings.TrimSpace(out.String()),nil
}
func translateMyMemory(text,source,target string)(string,error){
	q:=url.Values{};q.Set("q",text);q.Set("langpair",source+"|"+target)
	req,err:=http.NewRequest(http.MethodGet,"https://api.mymemory.translated.net/get?"+q.Encode(),nil);if err!=nil{return "",err}
	resp,err:=translationHTTP.Do(req);if err!=nil{return "",err};defer resp.Body.Close()
	body,err:=io.ReadAll(io.LimitReader(resp.Body,2<<20));if err!=nil||resp.StatusCode!=200{return "",fmt.Errorf("fallback unavailable")}
	var result struct{ResponseData struct{TranslatedText string `json:"translatedText"`} `json:"responseData"`;ResponseStatus int `json:"responseStatus"`}
	if err=json.Unmarshal(body,&result);err!=nil||result.ResponseStatus!=200{return "",fmt.Errorf("fallback translation failed")}
	return strings.TrimSpace(result.ResponseData.TranslatedText),nil
}
