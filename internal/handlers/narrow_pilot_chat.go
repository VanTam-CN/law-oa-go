package handlers

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"law-oa-go/internal/common"
)

const npChatMaxMessageChars = 4000

const npChatPrompt = "你是律所的接案助手。请结合对话，用自然、简短的简体中文直接回复。信息不足时可以追问，不要编造事实。你只能通过文字提供帮助，不能写入 OA，也不能声称已创建、修改或提交任何业务记录。"

func validNPChatHistory(messages []npChatMessage) bool {
	if len(messages) == 0 || len(messages) > 15 || len(messages)%2 == 0 {
		return false
	}
	total := 0
	for i, message := range messages {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		size := utf8.RuneCountInString(message.Content)
		total += size
		if message.Role != role || strings.TrimSpace(message.Content) == "" || strings.ContainsRune(message.Content, '\x00') || size > npChatMaxMessageChars || total > 16000 {
			return false
		}
	}
	return true
}

func (n *NarrowPilotHandler) Chat(c *gin.Context) {
	actor, ok := n.modelSettingsActor(c)
	if !ok {
		return
	}
	var body struct {
		SavedVersion string          `json:"saved_model_version"`
		Messages     []npChatMessage `json:"messages"`
	}
	if !npDecode(c, &body) {
		return
	}
	if strings.TrimSpace(body.SavedVersion) == "" || !validNPChatHistory(body.Messages) {
		npFail(c, &npError{"INVALID_REQUEST", http.StatusBadRequest})
		return
	}
	cfg, _, e := n.readModelSettings(c, actor, &body.SavedVersion)
	if e != nil {
		npFail(c, e)
		return
	}
	if !n.allowLLM(actor) {
		npFail(c, &npError{"LLM_RATE_LIMITED", http.StatusTooManyRequests})
		return
	}
	messages := append([]npChatMessage{{Role: "system", Content: npChatPrompt}}, body.Messages...)
	reply, e := n.llm.completion(c.Request.Context(), *cfg, messages, "", false)
	if e != nil {
		npFail(c, e)
		return
	}
	reply = strings.TrimSpace(reply)
	if reply == "" || strings.ContainsRune(reply, '\x00') || utf8.RuneCountInString(reply) > npChatMaxMessageChars {
		npFail(c, &npError{"LLM_RESPONSE_INVALID", http.StatusBadGateway})
		return
	}
	common.APISuccess(c, gin.H{"reply": reply})
}
