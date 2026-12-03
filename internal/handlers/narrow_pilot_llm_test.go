package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"law-oa-go/internal/middleware"
)

const npSyntheticAPIKey = "synthetic-test-key-7429"

type npResolverStub struct {
	answers []net.IPAddr
	err     error
}

func (r npResolverStub) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return r.answers, r.err
}

type npDoerFunc func(*http.Request) (*http.Response, error)

func (f npDoerFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

func npPublicResolver() npIPResolver {
	return npResolverStub{answers: []net.IPAddr{{IP: net.ParseIP("1.1.1.1")}}}
}

func npCompletion(content string) string {
	encoded, _ := json.Marshal(content)
	return `{"choices":[{"finish_reason":"stop","message":{"content":` + string(encoded) + `}}]}`
}

func npResponseDoer(status int, body string, calls *atomic.Int32) npHTTPDoer {
	return npDoerFunc(func(r *http.Request) (*http.Response, error) {
		if calls != nil {
			calls.Add(1)
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
}

func npTestLLMConfig() npLLMConfig {
	return npLLMConfig{BaseURL: "https://api.openai.com/v1", Model: "synthetic-model", APIKey: npSyntheticAPIKey}
}

func TestNPLLMTurnsPreserveCorrectionsReplayAndAssistantQuestion(t *testing.T) {
	n, r, token, _ := npContextFixture(t)
	t.Setenv("NP_LLM_ALLOWED_ORIGINS", "")
	n.llm.resolver = npPublicResolver()
	var mu sync.Mutex
	var sent []npChatRequest
	responses := []string{
		npCompletion(`{"description":"金额暂记为 100 元，待核实。","follow_up":"请确认约定金额？"}`),
		npCompletion(`{"description":"金额以更正后的 120 元为准。","follow_up":null}`),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body npChatRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Errorf("decode provider request: %v", err)
		}
		if req.Header.Get("Authorization") != "Bearer "+npSyntheticAPIKey {
			t.Errorf("provider authorization header missing synthetic key")
		}
		mu.Lock()
		sent = append(sent, body)
		index := len(sent) - 1
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, responses[index])
	}))
	defer server.Close()
	serverURL, _ := url.Parse(server.URL)
	localClient := &http.Client{Transport: &http.Transport{Proxy: nil}}
	n.llm.doer = npDoerFunc(func(req *http.Request) (*http.Response, error) {
		clone := req.Clone(req.Context())
		target := *clone.URL
		target.Scheme, target.Host = serverURL.Scheme, serverURL.Host
		clone.URL, clone.Host = &target, serverURL.Host
		return localClient.Do(clone)
	})
	createCode, createOut := npCall(t, r, token, http.MethodPost, "/contexts", map[string]interface{}{"intake_id": "intake-rev", "expected_revision": "legacy-intake-rev"})
	ctx := npData(t, createCode, createOut)
	ctxID := npString(t, ctx["id"], "context id")
	llm := map[string]string{"base_url": "https://api.openai.com/v1", "model": "synthetic-model", "api_key": npSyntheticAPIKey}
	request1 := map[string]interface{}{"request_id": "8c8586f4-2bc8-45df-98c2-2fab37cab32f", "expected_context_version": 1, "text": "合同金额是100元。", "llm": llm}
	code, out := npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", request1)
	first := npData(t, code, out)
	firstCandidate := npTestCandidate(t, first)
	firstCandidateID := npString(t, firstCandidate["id"], "first candidate id")
	if got := npString(t, firstCandidate["follow_up"], "follow-up"); got != "请确认约定金额？" {
		t.Fatalf("unexpected follow-up %q", got)
	}
	if first["context_version"] != float64(2) {
		t.Fatalf("first successful turn did not advance once: %v", first["context_version"])
	}
	n.rateMu.Lock()
	firstRateCount := len(n.rateLog["7"])
	n.rateMu.Unlock()
	code, replayOut := npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", request1)
	if code != http.StatusOK || len(sent) != 1 {
		t.Fatalf("replay issued another provider request: status=%d calls=%d", code, len(sent))
	}
	n.rateMu.Lock()
	if len(n.rateLog["7"]) != firstRateCount {
		t.Fatal("successful replay consumed LLM call quota")
	}
	n.rateMu.Unlock()
	if npData(t, code, replayOut)["context_version"] != float64(2) {
		t.Fatal("replay changed context version")
	}
	request2 := map[string]interface{}{"request_id": "f5275eb6-b69e-43b5-8f2e-97e5a1e0a363", "expected_context_version": 2, "text": "更正：不是100元，是120元。", "llm": llm}
	code, out = npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", request2)
	second := npData(t, code, out)
	secondCandidate := npTestCandidate(t, second)
	if second["context_version"] != float64(3) || len(secondCandidate["sources"].([]interface{})) != 2 {
		t.Fatalf("second successful turn did not preserve both originals: %#v", second)
	}
	if strings.Contains(npString(t, secondCandidate["description"], "description"), "100元") || !strings.Contains(npString(t, secondCandidate["description"], "description"), "120 元") {
		t.Fatal("candidate failed to honor the later correction")
	}
	if _, ok := secondCandidate["follow_up"]; ok {
		t.Fatal("null follow-up should be omitted from the candidate")
	}
	sources := secondCandidate["sources"].([]interface{})
	for i, want := range []string{"合同金额是100元。", "更正：不是100元，是120元。"} {
		if got := npString(t, sources[i].(map[string]interface{})["text"], "source text"); got != want {
			t.Fatalf("source %d changed: got %q want %q", i, got, want)
		}
	}
	mu.Lock()
	secondRequest := sent[1]
	mu.Unlock()
	if len(secondRequest.Messages) != 3 || secondRequest.Messages[1].Role != "assistant" || !strings.Contains(secondRequest.Messages[1].Content, "请确认约定金额？") {
		t.Fatalf("previous assistant question was not passed separately: %#v", secondRequest.Messages)
	}
	var userPayload struct {
		AcceptedOriginals []string `json:"accepted_originals"`
		CurrentOriginal   string   `json:"current_original"`
	}
	if err := json.Unmarshal([]byte(secondRequest.Messages[2].Content), &userPayload); err != nil {
		t.Fatal(err)
	}
	if len(userPayload.AcceptedOriginals) != 1 || userPayload.AcceptedOriginals[0] != "合同金额是100元。" || userPayload.CurrentOriginal != "更正：不是100元，是120元。" {
		t.Fatalf("LLM payload did not contain only the ordered user originals: %#v", userPayload)
	}
	if firstCandidateID == npString(t, secondCandidate["id"], "second candidate id") {
		t.Fatal("successful second turn did not replace candidate")
	}
}

func TestNPLLMInFlightHidesOldCandidateFromReadAndSourcePreparation(t *testing.T) {
	n, r, token, _ := npContextFixture(t)
	createCode, createOut := npCall(t, r, token, http.MethodPost, "/contexts", map[string]interface{}{"intake_id": "intake-rev", "expected_revision": "legacy-intake-rev"})
	ctxID := npString(t, npData(t, createCode, createOut)["id"], "context id")
	t.Setenv("NP_LLM_ALLOWED_ORIGINS", "")
	n.llm.resolver = npPublicResolver()
	var providerCalls atomic.Int32
	started, release := make(chan struct{}, 1), make(chan struct{})
	n.llm.doer = npDoerFunc(func(*http.Request) (*http.Response, error) {
		if providerCalls.Add(1) == 1 {
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(npCompletion(`{"description":"第一轮 LLM 候选","follow_up":null}`)))}, nil
		}
		started <- struct{}{}
		<-release
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(npCompletion(`{"description":"新的候选","follow_up":null}`)))}, nil
	})
	llm := map[string]string{"base_url": "https://api.openai.com/v1", "model": "synthetic-model", "api_key": npSyntheticAPIKey}
	code, firstOut := npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", map[string]interface{}{"request_id": "8b542148-8f40-44ee-8c06-fc081cd87992", "expected_context_version": 1, "text": "第一轮原话", "llm": llm})
	first := npData(t, code, firstOut)
	oldCandidate := npTestCandidate(t, first)
	oldID := npString(t, oldCandidate["id"], "old candidate id")
	body, _ := json.Marshal(map[string]interface{}{"request_id": "025ed80a-38ce-43c8-845b-3f833d50bb43", "expected_context_version": 2, "text": "第二轮原话", "llm": llm})
	request := httptest.NewRequest(http.MethodPost, "/contexts/"+ctxID+"/turns", strings.NewReader(string(body)))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { r.ServeHTTP(response, request); close(done) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("LLM request did not enter the synthetic provider")
	}
	inFlightCode, inFlightOut := npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", map[string]interface{}{"request_id": "025ed80a-38ce-43c8-845b-3f833d50bb43", "expected_context_version": 2, "text": "第二轮原话", "llm": llm})
	if inFlightCode != http.StatusConflict || inFlightOut["error"].(map[string]interface{})["code"] != "TURN_IN_PROGRESS" || providerCalls.Load() != 2 {
		t.Fatalf("same-session retry did not return TURN_IN_PROGRESS without another provider call: %d %#v calls=%d", inFlightCode, inFlightOut, providerCalls.Load())
	}
	getCode, getOut := npCall(t, r, token, http.MethodGet, "/contexts/"+ctxID, nil)
	view := npData(t, getCode, getOut)
	if view["saving"] != true || view["candidate"] != nil {
		t.Fatalf("old candidate remained visible during LLM request: %#v", view)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPut, "/", nil)
	c.Request.Header.Set("Authorization", "Bearer "+token)
	selection := &npSourceSelection{ContextID: ctxID, ExpectedContextVersion: 2, Fields: map[string]npFieldSelection{"description": {CandidateID: oldID, RequestedMode: "candidate_sources", Reviewed: true}}}
	row := map[string]interface{}{"id": "intake-rev", "client_id": 33, "metadata": "{}"}
	if _, e := n.prepareSource(c, row, selection, npString(t, oldCandidate["description"], "old description")); e == nil {
		t.Fatal("old candidate remained usable by prepareSource while LLM was in flight")
	}
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("LLM turn did not complete after synthetic response")
	}
	if response.Code != http.StatusOK {
		t.Fatalf("LLM turn status %d: %s", response.Code, response.Body.String())
	}
	var result map[string]interface{}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	newCandidate := npTestCandidate(t, npData(t, response.Code, result))
	if npString(t, newCandidate["id"], "new candidate id") == oldID || newCandidate["description"] != "据本次录入（待核实）：\n新的候选" {
		t.Fatalf("new candidate did not replace old candidate: %#v", newCandidate)
	}
}

func TestNPLLMFailureAndKeyBoundariesDoNotAdvance(t *testing.T) {
	t.Run("provider failure", func(t *testing.T) {
		n, r, token, _ := npContextFixture(t)
		t.Setenv("NP_LLM_ALLOWED_ORIGINS", "")
		var calls atomic.Int32
		n.llm.resolver = npPublicResolver()
		n.llm.doer = npResponseDoer(http.StatusTooManyRequests, `{"secret":"`+npSyntheticAPIKey+`"}`, &calls)
		createCode, createOut := npCall(t, r, token, http.MethodPost, "/contexts", map[string]interface{}{"intake_id": "intake-rev", "expected_revision": "legacy-intake-rev"})
		ctxID := npString(t, npData(t, createCode, createOut)["id"], "context id")
		code, out := npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", map[string]interface{}{"request_id": "c8199cc2-cdd2-4bc8-b171-29cf9f8477a0", "expected_context_version": 1, "text": "合成输入", "llm": npTestLLMConfig()})
		if code != http.StatusTooManyRequests || out["error"].(map[string]interface{})["code"] != "LLM_RATE_LIMITED" {
			t.Fatalf("unexpected provider 429 response: %d %#v", code, out)
		}
		if strings.Contains(fmt.Sprint(out), npSyntheticAPIKey) {
			t.Fatal("provider error echoed API key")
		}
		if calls.Load() != 1 || n.contexts[ctxID].Version != 1 || len(n.contexts[ctxID].Sources) != 0 || n.contexts[ctxID].LLMInFlight || n.contexts[ctxID].Mode != "" || n.contexts[ctxID].LLMOrigin != "" {
			t.Fatal("failed provider call changed turn state")
		}
	})
	t.Run("current input contains key", func(t *testing.T) {
		n, r, token, _ := npContextFixture(t)
		t.Setenv("NP_LLM_ALLOWED_ORIGINS", "")
		var calls atomic.Int32
		n.llm.resolver, n.llm.doer = npPublicResolver(), npResponseDoer(http.StatusOK, npCompletion(`{"description":"ok","follow_up":null}`), &calls)
		createCode, createOut := npCall(t, r, token, http.MethodPost, "/contexts", map[string]interface{}{"intake_id": "intake-rev", "expected_revision": "legacy-intake-rev"})
		ctxID := npString(t, npData(t, createCode, createOut)["id"], "context id")
		code, out := npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", map[string]interface{}{"request_id": "f3eb5213-76ea-4937-af1c-33d3a193b67a", "expected_context_version": 1, "text": "原话含有 " + npSyntheticAPIKey, "llm": npTestLLMConfig()})
		if code != http.StatusBadRequest || out["error"].(map[string]interface{})["code"] != "LLM_SENSITIVE_CONTENT_REJECTED" || calls.Load() != 0 {
			t.Fatalf("key-bearing current input was not blocked before forwarding: %d %#v calls=%d", code, out, calls.Load())
		}
		if n.contexts[ctxID].Version != 1 || len(n.contexts[ctxID].Sources) != 0 {
			t.Fatal("key-bearing current input advanced the context")
		}
	})
	t.Run("history contains key", func(t *testing.T) {
		n, r, token, _ := npContextFixture(t)
		t.Setenv("NP_LLM_ALLOWED_ORIGINS", "")
		n.llm.resolver = npPublicResolver()
		var calls atomic.Int32
		n.llm.doer = npResponseDoer(http.StatusOK, npCompletion(`{"description":"ok","follow_up":null}`), &calls)
		ctx := &npContext{ID: "history-key", Version: 1, Actor: "7", Access: mustNPAccessUUID(t, token), Intake: "intake-rev", Client: "33", Revision: "legacy-intake-rev", Created: time.Now(), Touched: time.Now(), AccessExpiry: time.Now().Add(15 * time.Minute), Replays: map[string]npTurnReplay{}, Sources: []npSource{{Text: "旧原话 " + npSyntheticAPIKey}}}
		n.contexts[ctx.ID] = ctx
		code, out := npCall(t, r, token, http.MethodPost, "/contexts/history-key/turns", map[string]interface{}{"request_id": "30b3ac2c-f489-4d50-9a9b-19d3d57b1510", "expected_context_version": 1, "text": "本轮新原话", "llm": npTestLLMConfig()})
		if code != http.StatusBadRequest || out["error"].(map[string]interface{})["code"] != "LLM_SENSITIVE_CONTENT_REJECTED" || calls.Load() != 0 {
			t.Fatalf("key-bearing history was not blocked: %d %#v calls=%d", code, out, calls.Load())
		}
		if ctx.Version != 1 || len(ctx.Sources) != 1 {
			t.Fatal("key-bearing history changed source history")
		}
	})
}

func TestNPLLMContextModeAndOriginAreBound(t *testing.T) {
	t.Run("stub mode cannot become llm", func(t *testing.T) {
		n, r, token, _ := npContextFixture(t)
		createCode, createOut := npCall(t, r, token, http.MethodPost, "/contexts", map[string]interface{}{"intake_id": "intake-rev", "expected_revision": "legacy-intake-rev"})
		ctxID := npString(t, npData(t, createCode, createOut)["id"], "context id")
		code, _ := npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", map[string]interface{}{"request_id": "ad8b2c94-00d6-40c5-aad8-27bec2fc23ae", "expected_context_version": 1, "text": "先用兼容模式"})
		if code != http.StatusOK || n.contexts[ctxID].Mode != "stub" {
			t.Fatal("first accepted stub turn did not bind stub mode")
		}
		var calls atomic.Int32
		n.llm.resolver, n.llm.doer = npPublicResolver(), npResponseDoer(http.StatusOK, npCompletion(`{"description":"x","follow_up":null}`), &calls)
		code, out := npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", map[string]interface{}{"request_id": "2960812c-8218-4d3a-9a67-c3d0963f10ae", "expected_context_version": 2, "text": "切换到模型", "llm": npTestLLMConfig()})
		if code != http.StatusConflict || out["error"].(map[string]interface{})["code"] != "CONTEXT_MODE_MISMATCH" || calls.Load() != 0 || n.contexts[ctxID].Version != 2 {
			t.Fatalf("stub session switched mode: status=%d out=%#v calls=%d", code, out, calls.Load())
		}
	})
	t.Run("llm origin cannot change on replay or next turn", func(t *testing.T) {
		n, r, token, _ := npContextFixture(t)
		t.Setenv("NP_LLM_ALLOWED_ORIGINS", "https://custom.example.test")
		n.llm.resolver = npPublicResolver()
		var calls atomic.Int32
		n.llm.doer = npResponseDoer(http.StatusOK, npCompletion(`{"description":"首轮候选","follow_up":null}`), &calls)
		createCode, createOut := npCall(t, r, token, http.MethodPost, "/contexts", map[string]interface{}{"intake_id": "intake-rev", "expected_revision": "legacy-intake-rev"})
		ctxID := npString(t, npData(t, createCode, createOut)["id"], "context id")
		first := map[string]interface{}{"request_id": "4f74a270-d810-40dd-8ad4-23bec0775f4c", "expected_context_version": 1, "text": "首轮原话", "llm": map[string]string{"base_url": "https://api.openai.com/v1", "model": "synthetic-model", "api_key": npSyntheticAPIKey}}
		code, _ := npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", first)
		if code != http.StatusOK || n.contexts[ctxID].Mode != "llm" || n.contexts[ctxID].LLMOrigin != "https://api.openai.com" {
			t.Fatal("first accepted LLM turn did not bind canonical origin")
		}
		other := map[string]string{"base_url": "https://custom.example.test/v1", "model": "synthetic-model", "api_key": npSyntheticAPIKey}
		first["llm"] = other
		code, out := npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", first)
		if code != http.StatusConflict || out["error"].(map[string]interface{})["code"] != "LLM_ORIGIN_MISMATCH" || calls.Load() != 1 {
			t.Fatalf("replay crossed provider origin: status=%d out=%#v calls=%d", code, out, calls.Load())
		}
		next := map[string]interface{}{"request_id": "e9b5ddab-c516-4d9b-8b73-9020bc0745f1", "expected_context_version": 2, "text": "次轮原话", "llm": other}
		code, out = npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", next)
		if code != http.StatusConflict || out["error"].(map[string]interface{})["code"] != "LLM_ORIGIN_MISMATCH" || calls.Load() != 1 || n.contexts[ctxID].Version != 2 || len(n.contexts[ctxID].Sources) != 1 {
			t.Fatalf("next turn crossed provider origin: status=%d out=%#v calls=%d", code, out, calls.Load())
		}
		legacy := map[string]interface{}{"request_id": "2a4c3fc8-e7da-4b6f-a3b4-8967e613c36f", "expected_context_version": 2, "text": "兼容模式"}
		code, out = npCall(t, r, token, http.MethodPost, "/contexts/"+ctxID+"/turns", legacy)
		if code != http.StatusConflict || out["error"].(map[string]interface{})["code"] != "CONTEXT_MODE_MISMATCH" || n.contexts[ctxID].Version != 2 {
			t.Fatalf("LLM session switched to stub mode: status=%d out=%#v", code, out)
		}
	})
}

func TestNPLLMRejectsAPIKeyInRawOrEncodedBasePath(t *testing.T) {
	var calls atomic.Int32
	for _, key := range []string{"synthetic-test-key-7429", "synthetic/test-key-7429"} {
		client := newNPLLMClient()
		client.resolver, client.doer = npPublicResolver(), npResponseDoer(http.StatusOK, npCompletion(`{"description":"ok","follow_up":null}`), &calls)
		encoded := url.PathEscape(key)
		for _, pathKey := range []string{key, encoded} {
			cfg := npLLMConfig{BaseURL: "https://api.openai.com/v1/" + pathKey, Model: "synthetic-model", APIKey: key}
			_, got := client.complete(context.Background(), cfg, nil, "原话", "", "", false)
			if got == nil || got.Code != "LLM_SENSITIVE_CONTENT_REJECTED" {
				t.Fatalf("API key in raw or escaped path was not rejected: key=%q path=%q err=%#v", key, pathKey, got)
			}
		}
	}
	if calls.Load() != 0 {
		t.Fatal("request with API key in URL path was sent")
	}
}

func mustNPAccessUUID(t *testing.T, token string) string {
	t.Helper()
	claims, err := middleware.ValidateToken(token)
	if err != nil {
		t.Fatal(err)
	}
	return claims.UUID
}

func TestNPModelTestUsesSyntheticPingAndRejectsKeyEcho(t *testing.T) {
	n, r, token, _ := npContextFixture(t)
	r.POST("/model-test", n.ModelTest)
	t.Setenv("NP_LLM_ALLOWED_ORIGINS", "")
	n.llm.resolver = npPublicResolver()
	var calls atomic.Int32
	n.llm.doer = npResponseDoer(http.StatusOK, npCompletion(`{"description":"echo `+npSyntheticAPIKey+`","follow_up":null}`), &calls)
	code, out := npCall(t, r, token, http.MethodPost, "/model-test", map[string]interface{}{"llm": npTestLLMConfig()})
	if code != http.StatusBadGateway || out["error"].(map[string]interface{})["code"] != "LLM_SENSITIVE_CONTENT_REJECTED" || strings.Contains(fmt.Sprint(out), npSyntheticAPIKey) {
		t.Fatalf("model test accepted or echoed API key: %d %#v", code, out)
	}
	if calls.Load() != 1 {
		t.Fatal("model test did not issue exactly one synthetic ping")
	}
	n.allowed["7"] = false
	calls.Store(0)
	code, out = npCall(t, r, token, http.MethodPost, "/model-test", map[string]interface{}{"llm": npTestLLMConfig()})
	if code != http.StatusForbidden || out["error"].(map[string]interface{})["code"] != "ASSISTANT_DISABLED" || calls.Load() != 0 {
		t.Fatal("model test bypassed assistant actor allowlist")
	}
}

func TestNPLLMProviderErrorCodesAndStrictOutput(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   string
	}{
		{http.StatusUnauthorized, "secret upstream body", "LLM_API_KEY_INVALID"},
		{http.StatusForbidden, "secret upstream body", "LLM_API_KEY_INVALID"},
		{http.StatusNotFound, "secret upstream body", "LLM_MODEL_UNAVAILABLE"},
		{http.StatusTooManyRequests, "secret upstream body", "LLM_RATE_LIMITED"},
		{http.StatusOK, `{"choices":[{"finish_reason":"stop","message":{"content":"not json"}}]}`, "LLM_RESPONSE_INVALID"},
		{http.StatusOK, npCompletion(`{"description":"x","description":"y","follow_up":null}`), "LLM_RESPONSE_INVALID"},
		{http.StatusOK, npCompletion(`{"description":"x","follow_up":"第一项？第二项？"}`), "LLM_RESPONSE_INVALID"},
	}
	for _, tc := range cases {
		t.Run(strconv.Itoa(tc.status)+"-"+tc.want, func(t *testing.T) {
			client := newNPLLMClient()
			client.resolver = npPublicResolver()
			client.doer = npResponseDoer(tc.status, tc.body, nil)
			_, got := client.complete(context.Background(), npTestLLMConfig(), nil, "合成原话", "", "", false)
			if got == nil || got.Code != tc.want {
				t.Fatalf("got %#v, want %s", got, tc.want)
			}
			if strings.Contains(got.Error(), npSyntheticAPIKey) || strings.Contains(got.Error(), "secret upstream body") {
				t.Fatal("provider detail or API key leaked through error")
			}
		})
	}
	client := newNPLLMClient()
	client.resolver, client.doer = npPublicResolver(), npDoerFunc(func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded })
	_, got := client.complete(context.Background(), npTestLLMConfig(), nil, "合成原话", "", "", false)
	if got == nil || got.Code != "LLM_NETWORK_ERROR" || got.Status != http.StatusGatewayTimeout {
		t.Fatalf("timeout was not classified separately: %#v", got)
	}
}

func TestNPLLMSSRFOriginAndPinnedTransport(t *testing.T) {
	t.Setenv("NP_LLM_ALLOWED_ORIGINS", "https://llm.example.test,https://api.openai.com")
	if _, err := prepareNPURL(npLLMConfig{BaseURL: "https://llm.example.test/v1"}); err != nil {
		t.Fatalf("configured exact origin rejected: %v", err)
	}
	for _, raw := range []string{
		"http://api.openai.com/v1",
		"https://user:pass@api.openai.com/v1",
		"https://api.openai.com:444/v1",
		"https://api.openai.com/v1?x=y",
		"https://evil.example/v1",
		"https://127.0.0.1/v1",
		"https://api.openai.com/v1/../admin",
		"https://api.openai.com/v1%2f..%2fadmin",
	} {
		if _, err := prepareNPURL(npLLMConfig{BaseURL: raw}); err == nil {
			t.Errorf("unsafe or unlisted URL accepted: %q", raw)
		}
	}
	t.Setenv("NP_LLM_ALLOWED_ORIGINS", "https://llm.example.test/private/path")
	if _, err := prepareNPURL(npLLMConfig{BaseURL: "https://api.openai.com/v1"}); err == nil {
		t.Fatal("allowlist accepted a path rather than an exact origin")
	}
	for _, raw := range []string{"127.0.0.1", "10.0.0.1", "169.254.1.1", "100.64.1.1", "192.0.2.1", "198.18.0.1", "203.0.113.1", "::1", "fd00::1", "fe80::1", "2001:db8::1"} {
		ip := net.ParseIP(raw)
		if _, ok := npPublicIP(ip); ok {
			t.Errorf("non-public address accepted: %s", raw)
		}
	}
	if _, ok := npPublicIP(net.ParseIP("1.1.1.1")); !ok {
		t.Fatal("public resolver address rejected")
	}
	var dialed string
	connect := npPinnedDialContext("api.openai.com", []netip.Addr{netip.MustParseAddr("1.1.1.1")}, func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = address
		return nil, errors.New("synthetic stop")
	})
	_, _ = connect(context.Background(), "tcp", "api.openai.com:443")
	if dialed != "1.1.1.1:443" {
		t.Fatalf("dial did not use the checked pinned IP: %q", dialed)
	}
	if _, err := connect(context.Background(), "tcp", "169.254.169.254:443"); err == nil {
		t.Fatal("dial accepted an unvalidated destination host")
	}
	client := npSafeHTTPClient("api.openai.com", []netip.Addr{netip.MustParseAddr("1.1.1.1")}, time.Second)
	transport := client.Transport.(*http.Transport)
	if transport.Proxy != nil {
		t.Fatal("safe transport inherited a system proxy")
	}
	if err := client.CheckRedirect(&http.Request{}, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatal("redirect policy did not stop redirects")
	}
	transport.CloseIdleConnections()
}
