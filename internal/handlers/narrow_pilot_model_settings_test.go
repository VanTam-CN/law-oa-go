// Copyright (c) 2026 Law OA Go Project
// Licensed under MIT

package handlers

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"law-oa-go/internal/middleware"
)

const npSettingsPath = "/api/v1/case-intake-assist/model-settings"

func npTestMasterKey(t *testing.T) {
	t.Helper()
	key := make([]byte, 32)
	rand.Read(key)
	path := filepath.Join(t.TempDir(), "model.key")
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(key)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NP_MODEL_KEY_FILE", path)
}

func npSettingsEngine(n *NarrowPilotHandler) *gin.Engine {
	r := gin.New()
	r.Use(middleware.IntakeNoStore, middleware.AuthMiddleware(), n.RequestBudget)
	r.GET(npSettingsPath, n.GetModelSettings)
	r.PUT(npSettingsPath, n.PutModelSettings)
	r.DELETE(npSettingsPath, n.DeleteModelSettings)
	r.POST("/model-test", n.ModelTest)
	r.POST("/contexts", n.CreateContext)
	r.POST("/contexts/:id/turns", n.Turn)
	return r
}

func npSettingsFixture(t *testing.T) (*NarrowPilotHandler, *gin.Engine, string) {
	t.Helper()
	n, _, token, db := npContextFixture(t)
	if err := db.Exec("CREATE TABLE np_model_settings (actor_id text PRIMARY KEY, version text NOT NULL, ciphertext blob NOT NULL)").Error; err != nil {
		t.Fatal(err)
	}
	npTestMasterKey(t)
	n.llm.resolver = npPublicResolver()
	t.Setenv("NP_LLM_ALLOWED_ORIGINS", "")
	return n, npSettingsEngine(n), token
}

func npSettingsPut(version, key string) map[string]string {
	return map[string]string{"expected_version": version, "base_url": npTestLLMConfig().BaseURL, "model": npTestLLMConfig().Model, "api_key": key}
}

func npRequireSettingsError(t *testing.T, status int, out map[string]interface{}, wantStatus int, wantCode string) {
	t.Helper()
	detail, _ := out["error"].(map[string]interface{})
	if status != wantStatus || detail["code"] != wantCode || out["data"] != nil || strings.Contains(fmt.Sprint(out), npSyntheticAPIKey) {
		t.Fatalf("expected %d %s, got %d %v", wantStatus, wantCode, status, out)
	}
}

func TestNPModelSettingsEncryptedAndAuthenticated(t *testing.T) {
	n, r, token := npSettingsFixture(t)
	code, out := npCall(t, r, token, "PUT", npSettingsPath, npSettingsPut("", npSyntheticAPIKey))
	version := npString(t, npData(t, code, out)["version"], "version")
	var row struct{ Ciphertext []byte }
	if err := n.db.Raw("SELECT ciphertext FROM np_model_settings WHERE actor_id = '7'").Scan(&row).Error; err != nil {
		t.Fatal(err)
	}
	for _, plaintext := range []string{npSyntheticAPIKey, npTestLLMConfig().BaseURL, npTestLLMConfig().Model} {
		if bytes.Contains(row.Ciphertext, []byte(plaintext)) {
			t.Fatal("found plaintext in storage")
		}
	}
	checkUnavailable := func() {
		t.Helper()
		status, out := npCall(t, r, token, "GET", npSettingsPath, nil)
		npRequireSettingsError(t, status, out, 503, "MODEL_SETTINGS_UNAVAILABLE")
		if len(out["error"].(map[string]interface{})) != 2 || strings.Contains(fmt.Sprint(out), base64.StdEncoding.EncodeToString(row.Ciphertext)) {
			t.Fatal("storage error disclosed ciphertext or internal details")
		}
	}
	write := func(q string, args ...interface{}) {
		t.Helper()
		if err := n.db.Exec(q, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, size := range []int{0, 1, 12, 27, 28} {
		write("UPDATE np_model_settings SET ciphertext = ? WHERE actor_id = '7'", row.Ciphertext[:size])
		checkUnavailable()
	}
	modified := bytes.Clone(row.Ciphertext)
	modified[len(modified)-1] ^= 1
	write("UPDATE np_model_settings SET ciphertext = ? WHERE actor_id = '7'", modified)
	checkUnavailable()
	write("UPDATE np_model_settings SET ciphertext = ?, version = ? WHERE actor_id = '7'", row.Ciphertext, uuid.NewString())
	checkUnavailable()
	write("UPDATE np_model_settings SET version = ?, actor_id = '8' WHERE actor_id = '7'", version)
	code, out = npCall(t, r, token, "POST", "/model-test", gin.H{"saved_model_version": version})
	npRequireSettingsError(t, code, out, 409, "MODEL_SETTINGS_CHANGED")
	// The same plaintext sealed for a different owner cannot be transplanted to actor 7.
	aead, e := npModelCipher()
	if e != nil {
		t.Fatal(e)
	}
	plain, _ := json.Marshal(npTestLLMConfig())
	sealed := aead.Seal(nil, nil, plain, npModelAAD("8", version))
	if bytes.Equal(sealed, aead.Seal(nil, nil, plain, npModelAAD("8", version))) {
		t.Fatal("reused nonce")
	}
	write("INSERT INTO np_model_settings (actor_id, version, ciphertext) VALUES ('7', ?, ?)", version, sealed)
	checkUnavailable()
	write("UPDATE np_model_settings SET ciphertext = ? WHERE actor_id = '7'", row.Ciphertext)
	t.Run("different master key", func(t *testing.T) { npTestMasterKey(t); checkUnavailable() })
	for _, path := range []string{"", "relative", filepath.Join(t.TempDir(), "missing")} {
		t.Run("invalid path", func(t *testing.T) { t.Setenv("NP_MODEL_KEY_FILE", path); checkUnavailable() })
	}
	for _, key := range []string{"not-base64!", base64.StdEncoding.EncodeToString(make([]byte, 16))} {
		t.Run("invalid key material", func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad-key")
			if err := os.WriteFile(path, []byte(key), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("NP_MODEL_KEY_FILE", path)
			checkUnavailable()
		})
	}
}

func TestNPModelSettingsAccessAndValidation(t *testing.T) {
	n, r, token := npSettingsFixture(t)
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		for _, auth := range []bool{false, true} {
			req := httptest.NewRequest(method, npSettingsPath, strings.NewReader("{}"))
			want := http.StatusUnauthorized
			if auth {
				n.allowed["7"] = false
				req.Header.Set("Authorization", "Bearer "+token)
				want = http.StatusForbidden
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != want || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
				t.Fatalf("%s: status=%d cache=%s", method, w.Code, w.Header().Get("Cache-Control"))
			}
		}
	}
	n.allowed["7"] = true
	for _, tc := range []struct{ field, value string }{
		{"base_url", "https://unknown.invalid/v1"}, {"base_url", "http://api.openai.com"},
		{"base_url", "https://api.openai.com/" + npSyntheticAPIKey}, {"model", npSyntheticAPIKey},
		{"base_url", "https://api.openai.com/%2573" + npSyntheticAPIKey[1:]}, {"model", "%73" + npSyntheticAPIKey[1:]},
		{"model", ""}, {"model", "bad\nmodel"}, {"api_key", "short"}, {"api_key", ""},
	} {
		body := npSettingsPut("", npSyntheticAPIKey)
		body[tc.field] = tc.value
		code, out := npCall(t, r, token, "PUT", npSettingsPath, body)
		if code != 400 || strings.Contains(fmt.Sprint(out), npSyntheticAPIKey) {
			t.Fatalf("unsafe %s accepted or echoed: %d", tc.field, code)
		}
	}
	n.llm.resolver = npResolverStub{answers: []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}}
	code, out := npCall(t, r, token, "PUT", npSettingsPath, npSettingsPut("", npSyntheticAPIKey))
	npRequireSettingsError(t, code, out, 400, "LLM_BASE_URL_INVALID")
	for _, method := range []string{"PUT", "DELETE"} {
		body := npSettingsPut("", npSyntheticAPIKey)
		delete(body, "expected_version")
		if method == "DELETE" {
			body = map[string]string{}
		}
		code, out := npCall(t, r, token, method, npSettingsPath, body)
		npRequireSettingsError(t, code, out, 400, "INVALID_REQUEST")
	}
	code, out = npCall(t, r, token, "GET", npSettingsPath, nil)
	if !reflect.DeepEqual(npData(t, code, out), map[string]interface{}{"configured": false}) {
		t.Fatal("invalid settings persisted")
	}
}

func TestNPModelSettingsLifecycle(t *testing.T) {
	n, r, token := npSettingsFixture(t)
	npExerciseSettings(t, n, r, token, "intake-rev", "legacy-intake-rev")
}

func TestNPPostgresModelSettingsLifecycle(t *testing.T) {
	f := npPostgresFixture(t)
	npTestMasterKey(t)
	f.handler.llm.resolver = npPublicResolver()
	t.Setenv("NP_LLM_ALLOWED_ORIGINS", "")
	npExerciseSettings(t, f.handler, npSettingsEngine(f.handler), f.token, f.id, f.revision)
}

func npExerciseSettings(t *testing.T, n *NarrowPilotHandler, r *gin.Engine, token, intake, revision string) {
	t.Helper()
	call := func(method, path string, body interface{}) (int, map[string]interface{}) {
		return npCall(t, r, token, method, path, body)
	}
	code, out := call("PUT", npSettingsPath, npSettingsPut("", npSyntheticAPIKey))
	first := npData(t, code, out)
	version := npString(t, first["version"], "version")
	if _, err := uuid.Parse(version); err != nil {
		t.Fatal("missing UUID version")
	}
	want := map[string]interface{}{"configured": true, "version": version, "base_url": npTestLLMConfig().BaseURL, "model": npTestLLMConfig().Model}
	code, out = call("GET", npSettingsPath, nil)
	if !reflect.DeepEqual(first, want) || !reflect.DeepEqual(npData(t, code, out), want) {
		t.Fatal("unexpected public settings fields")
	}
	code, out = call("PUT", npSettingsPath, npSettingsPut("", "synthetic-create-conflict"))
	npRequireSettingsError(t, code, out, 409, "MODEL_SETTINGS_CHANGED")
	// Two tabs race to replace the same revision. Only one key may win.
	type tabResult struct {
		code int
		out  map[string]interface{}
		key  string
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	done := make(chan tabResult, 2)
	for _, key := range []string{"synthetic-tab-a-456", "synthetic-tab-b-789"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			code, out := call("PUT", npSettingsPath, npSettingsPut(version, key))
			done <- tabResult{code, out, key}
		}()
	}
	close(start)
	wg.Wait()
	close(done)
	var current, currentKey string
	var winners int
	for result := range done {
		if result.code == 200 {
			winners++
			current = npString(t, npData(t, result.code, result.out)["version"], "version")
			currentKey = result.key
		} else {
			npRequireSettingsError(t, result.code, result.out, 409, "MODEL_SETTINGS_CHANGED")
		}
	}
	if winners != 1 || current == version {
		t.Fatalf("unexpected concurrent write outcome: winners=%d", winners)
	}
	code, out = call("DELETE", npSettingsPath, gin.H{"expected_version": version})
	npRequireSettingsError(t, code, out, 409, "MODEL_SETTINGS_CHANGED")
	code, out = call("POST", "/model-test", gin.H{"saved_model_version": version})
	npRequireSettingsError(t, code, out, 409, "MODEL_SETTINGS_CHANGED")
	var calls atomic.Int32
	n.llm.doer = npDoerFunc(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		var body npChatRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Model != npTestLLMConfig().Model || req.URL.String() != npTestLLMConfig().BaseURL+"/chat/completions" || req.Header.Get("Authorization") != "Bearer "+currentKey {
			t.Fatal("wrong saved destination, model or key")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(npCompletion(`{"description":"合成回复","follow_up":null}`)))}, nil
	})
	selection := gin.H{"saved_model_version": current}
	for _, extra := range []gin.H{{"llm": npTestLLMConfig()}, {"llm": nil}, {"base_url": "https://api.deepseek.com"}, {"model": "override"}, {"api_key": "override"}} {
		extra["saved_model_version"] = current
		code, out = call("POST", "/model-test", extra)
		npRequireSettingsError(t, code, out, 400, "INVALID_REQUEST")
	}
	code, out = call("POST", "/model-test", selection)
	if npData(t, code, out)["ok"] != true {
		t.Fatal("saved-model ping failed")
	}
	code, out = call("POST", "/contexts", gin.H{"intake_id": intake, "expected_revision": revision})
	path := "/contexts/" + npString(t, npData(t, code, out)["id"], "id") + "/turns"
	nullTurn := gin.H{"request_id": uuid.NewString(), "expected_context_version": 1, "text": "合成原话", "llm": nil}
	code, out = call("POST", path, nullTurn)
	npRequireSettingsError(t, code, out, 400, "INVALID_REQUEST")
	turn := gin.H{"request_id": uuid.NewString(), "expected_context_version": 1, "text": "合成原话", "saved_model_version": version}
	code, out = call("POST", path, turn)
	npRequireSettingsError(t, code, out, 409, "MODEL_SETTINGS_CHANGED")
	turn["saved_model_version"] = current
	turn["llm"] = npTestLLMConfig()
	code, out = call("POST", path, turn)
	npRequireSettingsError(t, code, out, 400, "INVALID_REQUEST")
	delete(turn, "llm")
	code, out = call("POST", path, turn)
	if npData(t, code, out)["context_version"] != float64(2) || strings.Contains(fmt.Sprint(out), currentKey) {
		t.Fatal("saved-model turn failed or exposed key")
	}
	code, out = call("DELETE", npSettingsPath, gin.H{"expected_version": current})
	if !reflect.DeepEqual(npData(t, code, out), map[string]interface{}{"configured": false}) {
		t.Fatal("unexpected delete result")
	}
	code, out = call("POST", path, turn)
	npRequireSettingsError(t, code, out, 409, "MODEL_SETTINGS_CHANGED")
	code, out = call("DELETE", npSettingsPath, gin.H{"expected_version": current})
	npRequireSettingsError(t, code, out, 409, "MODEL_SETTINGS_CHANGED")
	code, out = call("GET", npSettingsPath, nil)
	if calls.Load() != 2 || !reflect.DeepEqual(npData(t, code, out), map[string]interface{}{"configured": false}) {
		t.Fatal("unexpected provider calls or residual settings")
	}
}
