package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/gin-gonic/gin"
)

const npPreviewPath = "/api/v1/case-intake-assist/intake-preview"

func TestNPIntakePreviewReadOnly(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	statements := []string{"案名是欠薪咨询，这是劳动争议。", "争议发生于2024年2月29日。"}
	content := `{"fields":[{"key":"title","value":"欠薪咨询","quote":"案名是欠薪咨询"},{"key":"caseType","value":"labor","quote":"这是劳动争议"},{"key":"disputeDate","value":"2024-02-29","quote":"争议发生于2024年2月29日"}],"questions":["jurisdiction"]}`
	calls := 0
	n.llm.doer = npDoerFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		var body npChatRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		want := []npChatMessage{{"system", npPreviewPrompt()}, {"user", strings.Join(statements, "\n\n")}}
		if !reflect.DeepEqual(body.Messages, want) || body.ResponseFormat["type"] != "json_object" || body.MaxTokens != 4096 || body.Model != npTestLLMConfig().Model || req.Header.Get("Authorization") != "Bearer "+npSyntheticAPIKey {
			t.Fatal("unexpected provider request")
		}
		return npResponseDoer(200, npCompletion(content), nil).Do(req)
	})
	changes := func() int {
		t.Helper()
		var count int
		if err := n.db.Raw("SELECT total_changes()").Scan(&count).Error; err != nil {
			t.Fatal(err)
		}
		return count
	}
	before := changes()
	status, out := npCall(t, r, token, "POST", npPreviewPath, gin.H{"saved_model_version": version, "statements": statements})
	data := npData(t, status, out)
	var want map[string]interface{}
	if err := json.Unmarshal([]byte(strings.Replace(content, `["jurisdiction"]`, `["诉讼地是否已经确定？"]`, 1)), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(data, want) || calls != 1 || changes() != before || len(n.contexts) != 0 {
		t.Fatalf("unexpected preview or side effects: %v", data)
	}
}

func TestNPIntakePreviewLocalGuards(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	var calls atomic.Int32
	n.llm.doer = npResponseDoer(200, npCompletion(`{"fields":[],"questions":[]}`), &calls)
	body := gin.H{"statements": []string{"陈述"}}
	check := func(status int, code string) {
		t.Helper()
		got, out := npCall(t, r, token, "POST", npPreviewPath, body)
		npRequireSettingsError(t, got, out, status, code)
		if calls.Load() != 0 {
			t.Fatal("unexpected upstream call")
		}
	}
	check(400, "INVALID_REQUEST")
	body["saved_model_version"] = "stale"
	check(409, "MODEL_SETTINGS_CHANGED")
	body["saved_model_version"] = version
	n.allowed["7"] = false
	check(403, "ASSISTANT_DISABLED")
	n.allowed["7"] = true
	body["llm"] = npTestLLMConfig()
	check(400, "INVALID_REQUEST")
	delete(body, "llm")
	unit := strings.Repeat("🙂", 4000)
	for _, invalid := range [][]string{nil, {" "}, {"a\x00b"}, {unit + "中"}, {unit, unit, unit, unit, "中"}, {"1", "2", "3", "4", "5", "6", "7", "8", "9"}} {
		body["statements"] = invalid
		check(400, "INVALID_REQUEST")
	}
	if !validNPPreviewStatements([]string{unit, unit, unit, unit}) || !validNPPreviewStatements([]string{"1", "2", "3", "4", "5", "6", "7", "8"}) {
		t.Fatal("inclusive limit rejected")
	}
	body["statements"] = []string{npSyntheticAPIKey}
	check(400, "LLM_SENSITIVE_CONTENT_REJECTED")
	body["statements"] = []string{"陈述"}
	for n.allowLLM("7") {
	}
	check(429, "LLM_RATE_LIMITED")
}

func TestNPIntakePreviewEvidence(t *testing.T) {
	valid := []npPreviewField{
		{"title", "纠纷", "合同纠纷"}, {"description", "已经收函", "已经收函"}, {"jurisdiction", "广州", "诉讼地为广州"},
		{"businessArea", "公司与并购", "公司与并购"}, {"subArea", "工程合同", "工程合同"}, {"sourceChannel", "律师转介", "律师转介"},
		{"caseType", "ma", "并购重组"}, {"disputeDate", "2024-02-29", "2024-02-29发生争议"},
	}
	invalid := []npPreviewField{
		{"party", "对方", "对方"}, {"caseType", "劳动争议", "劳动争议"}, {"caseType", "labor", "知识产权"},
		{"businessArea", "金融", "金融"}, {"subArea", "工程", "工程"}, {"sourceChannel", "广告", "广告"},
		{"disputeDate", "2025-02-29", "2025-02-29"}, {"disputeDate", "2026-01-02", "2026-01-03"},
		{"title", "一审已判决", "准备咨询"}, {"jurisdiction", "北京", "广州"}, {"description", "", "空"},
	}
	for _, tc := range []struct {
		fields []npPreviewField
		valid  bool
	}{{valid, true}, {invalid, false}} {
		for _, field := range tc.fields {
			raw, err := json.Marshal(npIntakePreview{[]npPreviewField{field}, []string{}})
			if err != nil {
				t.Fatal(err)
			}
			preview, e := parseNPIntakePreview(string(raw), []string{field.Quote, "第二条"}, npSyntheticAPIKey)
			if e != nil || (len(preview.Fields) == 1) != tc.valid {
				t.Errorf("unexpected validation result for %v: %v", field, e)
			}
		}
	}
	for _, raw := range []string{
		`{"fields":[null],"questions":[]}`, `{"fields":[{"key":"title","value":"甲"}],"questions":[]}`,
		`{"fields":[],"questions":[null]}`, `{"fields":"bad","questions":[]}`, `{"fields":[],"questions":"bad"}`,
		`{"fields":[],"questions":null}`, `{"fields":[]}`, `{"fields":[],"fields":[],"questions":[]}`,
		`{"fields":[],"questions":[],"parties":[]}`,
		`{"fields":[{"key":"party","value":123,"quote":"甲"}],"questions":[]}`,
	} {
		if _, e := parseNPIntakePreview(raw, []string{"甲", "乙"}, npSyntheticAPIKey); e == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestNPIntakePreviewCompletionErrors(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	for _, tc := range []struct{ finish, content, diagnostic, code string }{
		{"length", "", "输出上限", "LLM_OUTPUT_TRUNCATED"}, {"length", `{"fields":[],"questions":[]}`, "输出上限", "LLM_OUTPUT_TRUNCATED"}, {"stop", "  ", "正文", "LLM_EMPTY_REPLY"},
	} {
		var calls atomic.Int32
		raw, _ := json.Marshal(gin.H{"choices": []gin.H{{"finish_reason": tc.finish, "message": gin.H{"content": tc.content, "reasoning_content": "private reasoning"}}}})
		n.llm.doer = npResponseDoer(200, string(raw), &calls)
		status, out := npCall(t, r, token, "POST", npPreviewPath, gin.H{"saved_model_version": version, "statements": []string{"陈述"}})
		npRequireSettingsError(t, status, out, 502, tc.code)
		msg := out["error"].(map[string]interface{})["message"].(string)
		if calls.Load() != 1 || !strings.Contains(msg, tc.diagnostic) || strings.Contains(msg, "private reasoning") {
			t.Fatal("unexpected completion diagnostic")
		}
	}
}

func TestNPPreviewReadDeadline(t *testing.T) {
	client := newNPLLMClient()
	client.resolver = npPublicResolver()
	client.doer = npDoerFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(iotest.ErrReader(context.DeadlineExceeded))}, nil
	})
	_, e := client.completion(context.Background(), npTestLLMConfig(), []npChatMessage{{"user", "陈述"}}, "", true)
	if e == nil || e.Status != http.StatusGatewayTimeout || e.Code != "LLM_NETWORK_ERROR" {
		t.Fatalf("wrong body-read timeout: %v", e)
	}
}

func TestNPIntakePreviewGameInfringementKeepsVerifiedFields(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	const fact = "虚构甲杉社诉虚构乙沙社游戏侵权"
	body := gin.H{"saved_model_version": version, "statements": []string{"新建案情，" + fact + "，请帮我准备接案表"}}
	for _, tc := range []struct{ content, title string }{
		{`{"fields":[{"key":"caseType","value":"intellectual","quote":"游戏侵权"},{"key":"title","value":"游戏侵权","quote":"游戏侵权"},{"key":"plaintiff","value":"虚构甲杉社","quote":"虚构甲杉社"},{"key":"description","value":"法院已经立案","quote":"法院已经立案"}],"questions":["caseType","plaintiff"]}`, "游戏侵权"},
		{`{"fields":[],"questions":["caseType"]}`, fact},
	} {
		n.llm.doer = npResponseDoer(200, npCompletion(tc.content), nil)
		status, out := npCall(t, r, token, "POST", npPreviewPath, body)
		data := npData(t, status, out)
		want := []interface{}{
			map[string]interface{}{"key": "title", "value": tc.title, "quote": tc.title},
			map[string]interface{}{"key": "description", "value": fact, "quote": fact},
		}
		if !reflect.DeepEqual(data["fields"], want) || !reflect.DeepEqual(data["questions"], []interface{}{npIntakeQuestions["caseType"]}) {
			t.Fatalf("unexpected preview %v", data)
		}
	}
	for _, content := range []string{
		`{"fields":[{"key":"title","value":"游戏侵权","quote":"游戏侵权"},{"key":"plaintiff","value":"\u0073ynthetic-test-key-7429","quote":"无依据"}],"questions":[]}`,
		`{"fields":[],"questions":["\u0073ynthetic-test-key-7429"]}`,
	} {
		n.llm.doer = npResponseDoer(200, npCompletion(content), nil)
		status, out := npCall(t, r, token, "POST", npPreviewPath, body)
		npRequireSettingsError(t, status, out, 502, "LLM_SENSITIVE_CONTENT_REJECTED")
	}
}
