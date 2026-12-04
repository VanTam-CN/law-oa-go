package handlers

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
)

const npChatPath = "/api/v1/case-intake-assist/chat"

func npChatFixture(t *testing.T) (*NarrowPilotHandler, *gin.Engine, string, string) {
	t.Helper()
	n, r, token := npSettingsFixture(t)
	r.POST(npChatPath, n.Chat)
	status, out := npCall(t, r, token, "PUT", npSettingsPath, npSettingsPut("", npSyntheticAPIKey))
	return n, r, token, npString(t, npData(t, status, out)["version"], "version")
}

func TestNPChatTwoTurns(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	history := []npChatMessage{{"user", "我刚收到一封催款函。"}}
	replies := []string{"函件写的还款期限是哪一天？", "可以先核对合同约定和函件日期。"}
	calls := 0
	n.llm.doer = npDoerFunc(func(req *http.Request) (*http.Response, error) {
		var raw map[string]json.RawMessage
		if err := json.NewDecoder(req.Body).Decode(&raw); err != nil {
			t.Fatal(err)
		}
		want := append([]npChatMessage{{"system", npChatPrompt}}, history...)
		var got []npChatMessage
		if json.Unmarshal(raw["messages"], &got) != nil || !reflect.DeepEqual(want, got) || raw["response_format"] != nil {
			t.Fatalf("incorrect chat request: %v", got)
		}
		if req.URL.String() != npTestLLMConfig().BaseURL+"/chat/completions" || req.Header.Get("Authorization") != "Bearer "+npSyntheticAPIKey || string(raw["model"]) != `"synthetic-model"` {
			t.Fatal("saved model settings not used")
		}
		reply := replies[calls]
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(npCompletion(reply)))}, nil
	})
	for i, reply := range replies {
		code, out := npCall(t, r, token, "POST", npChatPath, gin.H{"saved_model_version": version, "messages": history})
		data := npData(t, code, out)
		if !reflect.DeepEqual(data, map[string]interface{}{"reply": reply}) || calls != i+1 || len(n.contexts) != 0 {
			t.Fatalf("unexpected turn %d: %v", i+1, data)
		}
		history = append(history, npChatMessage{"assistant", data["reply"].(string)}, npChatMessage{"user", "下个月十号。"})
	}
}

func TestNPChatHistoryBudgetAndOrder(t *testing.T) {
	full := strings.Repeat("🙂", 4000)
	maxHistory := make([]npChatMessage, 15)
	for i := range maxHistory {
		maxHistory[i] = npChatMessage{Role: []string{"user", "assistant"}[i%2], Content: "中"}
	}
	exact := []npChatMessage{{"user", full}, {"assistant", full}, {"user", full}, {"assistant", strings.Repeat("🙂", 3999)}, {"user", "中"}}
	for _, history := range [][]npChatMessage{exact, maxHistory} {
		if !validNPChatHistory(history) {
			t.Fatal("inclusive boundary rejected")
		}
	}
	for _, history := range [][]npChatMessage{
		nil, {{"assistant", "x"}}, {{"system", "x"}}, {{"tool", "x"}}, {{"user", "  "}},
		{{"user", "a"}, {"assistant", "b"}}, {{"user", "a"}, {"user", "b"}, {"user", "c"}},
		{{"user", full + "x"}}, append(maxHistory, npChatMessage{"assistant", "x"}, npChatMessage{"user", "x"}),
	} {
		if validNPChatHistory(history) {
			t.Fatal("invalid history accepted")
		}
	}
	exact[4].Content += "中"
	if validNPChatHistory(exact) {
		t.Fatal("16001 characters accepted")
	}
}

func TestNPChatLocalGuards(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	var calls atomic.Int32
	n.llm.doer = npResponseDoer(200, npCompletion("合成回复"), &calls)
	body := gin.H{"messages": []npChatMessage{{"user", "你好"}}}
	check := func(status int, code string) {
		t.Helper()
		got, out := npCall(t, r, token, "POST", npChatPath, body)
		npRequireSettingsError(t, got, out, status, code)
		if calls.Load() != 0 {
			t.Fatal("local rejection contacted provider")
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
	body["messages"] = []npChatMessage{{"system", "系统提示"}}
	check(400, "INVALID_REQUEST")
	body["messages"] = []npChatMessage{{"user", "你好"}, {"assistant", npSyntheticAPIKey}, {"user", "继续"}}
	check(400, "LLM_SENSITIVE_CONTENT_REJECTED")
	body["messages"] = []npChatMessage{{"user", "你好"}}
	n.llm.resolver = npResolverStub{answers: []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}}
	check(400, "LLM_BASE_URL_INVALID")
	n.llm.resolver = npPublicResolver()
	// The ping and chat endpoints draw on the same actor's quota.
	n.llm.doer = npDoerFunc(func(req *http.Request) (*http.Response, error) {
		var body npChatRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.ResponseFormat["type"] != "json_object" {
			t.Fatal("model test must request JSON output")
		}
		return npResponseDoer(200, npCompletion(`{"description":"收到","follow_up":null}`), &calls).Do(req)
	})
	for i := 2; i < npLLMRateLimit; i++ {
		got, out := npCall(t, r, token, "POST", "/model-test", gin.H{"saved_model_version": version})
		if npData(t, got, out)["ok"] != true {
			t.Fatal("model test rejected its JSON reply")
		}
	}
	calls.Store(0)
	check(429, "LLM_RATE_LIMITED")
}

func TestNPChatProviderErrors(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	for _, tc := range []struct {
		status     int
		body       string
		wantStatus int
		code       string
	}{
		{200, npCompletion(" \n "), 502, "LLM_RESPONSE_INVALID"},
		{200, npCompletion(strings.Repeat("中", 4001)), 502, "LLM_RESPONSE_INVALID"},
		{200, strings.Replace(npCompletion("半句"), "stop", "length", 1), 502, "LLM_RESPONSE_INVALID"},
		{200, strings.Replace(npCompletion(npSyntheticAPIKey), "synthetic", `\u0073ynthetic`, 1), 502, "LLM_SENSITIVE_CONTENT_REJECTED"},
		{401, "private upstream detail " + npSyntheticAPIKey, 502, "LLM_API_KEY_INVALID"},
	} {
		n.llm.doer = npResponseDoer(tc.status, tc.body, nil)
		code, out := npCall(t, r, token, "POST", npChatPath, gin.H{"saved_model_version": version, "messages": []npChatMessage{{"user", "你好"}}})
		npRequireSettingsError(t, code, out, tc.wantStatus, tc.code)
	}
}
