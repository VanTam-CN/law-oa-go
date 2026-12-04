// Copyright (c) 2026 Law OA Go Project
// Licensed under MIT

package handlers

import (
	"sync"
	"time"

	gin "github.com/gin-gonic/gin"
	gorm "gorm.io/gorm"
)

// NarrowPilotHandler serves the first assistant slice: only the description
// of an existing owned draft is admitted.
type NarrowPilotHandler struct {
	h        *DemoAggregateHandler
	db       *gorm.DB
	allowed  map[string]bool
	mu       sync.Mutex
	contexts map[string]*npContext
	llm      *npLLMClient
	rateMu   sync.Mutex
	rateLog  map[string][]time.Time
}

type npError struct {
	Code   string
	Status int
}

var (
	npCompletionTruncated = &npError{"LLM_OUTPUT_TRUNCATED", 502}
	npCompletionEmpty     = &npError{"LLM_EMPTY_REPLY", 502}
)

func (e *npError) Error() string { return e.Code }
func npFail(c *gin.Context, e *npError) {
	npFailWithShapeReason(c, e, "")
}

func npFailWithShapeReason(c *gin.Context, e *npError, reason npShapeReason) {
	message := map[string]string{
		"MODEL_SETTINGS_CHANGED":         "模型设置已变更，请重新读取后再试。",
		"MODEL_SETTINGS_UNAVAILABLE":     "暂时无法安全访问模型设置。",
		"LLM_API_KEY_INVALID":            "模型服务认证未通过，请检查当前填写的 Key。",
		"LLM_MODEL_UNAVAILABLE":          "模型服务未找到该模型或当前账号无权使用。",
		"LLM_RATE_LIMITED":               "模型服务请求过于频繁，请稍后重试。",
		"LLM_NETWORK_ERROR":              "暂时无法连接模型服务，请稍后重试。",
		"LLM_OUTPUT_TRUNCATED":           "模型已达到输出上限，本次答复不完整。请缩短输入或更换模型后重试。",
		"LLM_EMPTY_REPLY":                "模型没有返回答复正文，请重试或更换模型。",
		"LLM_RESPONSE_INVALID":           "模型服务返回内容无法安全解析，本轮未接受。",
		"LLM_BASE_URL_INVALID":           "模型服务地址不受允许或无法安全连接。",
		"LLM_SENSITIVE_CONTENT_REJECTED": "输入或模型回复含有当前 Key，本轮已拒绝且未发送或接受。",
		"INTAKE_DRAFT_REVISION_CONFLICT": "草稿版本已变化，本次未写入。未保存输入已保留，请重新加载后逐字段核对。",
		"UPDATE_PROTOCOL_REQUIRED":       "此草稿已有来源历史，请刷新页面；首切片仅支持摘要的局部保存。",
		"SOURCE_SELECTION_STALE":         "候选或来源已失效，请重新整理并核对；当前文字保留。",
		"SAVE_GUARD_BUSY":                "原保存仍在处理，结果待核实；请沿用原键回查或明确结束。",
		"SAVE_REQUEST_ABANDONED":         "原保存已明确结束，迟到请求未写入。",
		"MATERIAL_EDIT_NOT_SUPPORTED":    "摘要整理不接受材料变更，请使用原生材料入口。",
	}[e.Code]
	if message == "" {
		message = "操作未完成，请保留输入并核对当前草稿或保存结果"
	}
	detail := gin.H{"code": e.Code, "message": message}
	switch e {
	case npPreviewFormat:
		detail["category"] = "format"
	case npPreviewShape:
		detail["category"] = "shape"
		if reason != "" {
			detail["shape_reason"] = reason
		}
	case npPreviewEnvelope:
		detail["category"] = "envelope"
	}
	c.JSON(e.Status, gin.H{"success": false, "error": detail})
}

type npFieldSelection struct {
	CandidateID   string `json:"candidate_id"`
	RequestedMode string `json:"requested_mode"`
	Reviewed      bool   `json:"reviewed"`
}
type npSourceSelection struct {
	ContextID              string                      `json:"context_id"`
	ExpectedContextVersion int                         `json:"expected_context_version"`
	Fields                 map[string]npFieldSelection `json:"fields"`
}
type npSourcePack struct {
	ContextID        string     `json:"context_id"`
	ContextVersion   int        `json:"context_version"`
	CandidateID      string     `json:"candidate_id"`
	OriginalRevision string     `json:"original_revision"`
	Description      string     `json:"description"`
	Sources          []npSource `json:"sources"`
	ReviewedBy       string     `json:"reviewed_by"`
	ReviewedAt       time.Time  `json:"reviewed_at"`
}
type npSource struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Text       string    `json:"text"`
	Turn       int       `json:"turn"`
	EnteredBy  string    `json:"entered_by"`
	AcceptedAt time.Time `json:"accepted_at"`
}
