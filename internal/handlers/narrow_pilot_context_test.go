// Copyright (c) 2026 Law OA Go Project
// Licensed under MIT

package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"law-oa-go/internal/config"
	"law-oa-go/internal/middleware"
	"law-oa-go/internal/models"

	gin "github.com/gin-gonic/gin"
	"github.com/google/uuid"
	gorm "gorm.io/gorm"
)

func npContextFixture(t *testing.T) (*NarrowPilotHandler, *gin.Engine, string, *gorm.DB) {
	t.Helper()
	h, db := newDraftRevisionDB(t)
	if err := db.AutoMigrate(&models.AuthTokenSession{}); err != nil {
		t.Fatal(err)
	}
	middleware.InitJWT(&config.Config{JWT: config.JWTConfig{Secret: strings.Repeat("n", 40)}})
	token, _, err := middleware.GenerateToken(7, "np-lawyer", "lawyer")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := middleware.ValidateToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AuthTokenSession{ID: uuid.NewString(), UserID: 7, AccessTokenUUID: claims.UUID, RefreshTokenUUID: uuid.NewString(), AccessTokenExpires: time.Now().Add(15 * time.Minute), RefreshTokenExpires: time.Now().Add(time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	t.Setenv("NP_ASSISTANT_ACTORS", "7")
	n := NewNarrowPilotHandler(h)
	r := gin.New()
	r.Use(middleware.AuthMiddleware())
	r.POST("/contexts", n.CreateContext)
	r.GET("/contexts/:id", n.GetContext)
	r.DELETE("/contexts/:id", n.DeleteContext)
	r.POST("/contexts/:id/turns", n.Turn)
	return n, r, token, db
}

func npCall(t *testing.T, r http.Handler, token, method, path string, body interface{}) (int, map[string]interface{}) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var out map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode status %d: %s", w.Code, w.Body.String())
	}
	return w.Code, out
}

func npData(t *testing.T, code int, out map[string]interface{}) map[string]interface{} {
	t.Helper()
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, out)
	}
	data, ok := out["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("payload data is not an object: %v", out)
	}
	return data
}

func npTestCandidate(t *testing.T, out map[string]interface{}) map[string]interface{} {
	t.Helper()
	candidate, ok := out["candidate"].(map[string]interface{})
	if !ok {
		t.Fatalf("payload has no candidate: %v", out)
	}
	return candidate
}

func npString(t *testing.T, value interface{}, label string) string {
	t.Helper()
	text, ok := value.(string)
	if !ok {
		t.Fatalf("%s is not a string: %v", label, value)
	}
	return text
}

func TestNPMultiTurnInvalidationAndSessionExpiry(t *testing.T) {
	n, r, token, db := npContextFixture(t)
	code, out := npCall(t, r, token, "POST", "/contexts", map[string]interface{}{"intake_id": "intake-rev", "expected_revision": "legacy-intake-rev"})
	ctx := npData(t, code, out)
	id := npString(t, ctx["id"], "context id")
	expiresAt := npString(t, ctx["expires_at"], "context expiry")
	expiry, err := time.Parse(time.RFC3339Nano, expiresAt)
	if err != nil {
		t.Fatalf("parse context expiry: %v", err)
	}
	if time.Until(expiry) > 16*time.Minute {
		t.Fatal("expiry exceeded actual access session")
	}
	turn := map[string]interface{}{"request_id": uuid.NewString(), "expected_context_version": 1, "text": "虚构：交付日期尚待核对。"}
	code, out = npCall(t, r, token, "POST", "/contexts/"+id+"/turns", turn)
	first := npData(t, code, out)
	oldID := npString(t, npTestCandidate(t, first)["id"], "candidate id")
	code, out = npCall(t, r, token, "POST", "/contexts/"+id+"/turns", turn)
	if npData(t, code, out)["context_version"] != float64(2) {
		t.Fatal("duplicate accepted twice")
	}
	turn["text"] = "异参"
	code, _ = npCall(t, r, token, "POST", "/contexts/"+id+"/turns", turn)
	if code != 409 {
		t.Fatal("reused turn key not rejected")
	}
	code, out = npCall(t, r, token, "POST", "/contexts/"+id+"/turns", map[string]interface{}{"request_id": uuid.NewString(), "expected_context_version": 2, "text": "补充：尚未确认具体日期。"})
	latest := npTestCandidate(t, npData(t, code, out))
	sources, ok := latest["sources"].([]interface{})
	if !ok {
		t.Fatalf("candidate has no source list: %v", latest)
	}
	if latest["id"] == oldID || len(sources) != 2 {
		t.Fatal("candidate not replaced or accepted sources lost")
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPut, "/", nil).WithContext(context.Background())
	c.Request.Header.Set("Authorization", "Bearer "+token)
	c.Set("user_id", uint(7))
	selection := &npSourceSelection{ContextID: id, ExpectedContextVersion: 2, Fields: map[string]npFieldSelection{"description": {CandidateID: oldID, RequestedMode: "candidate_sources", Reviewed: true}}}
	row := map[string]interface{}{"id": "intake-rev", "client_id": 33, "metadata": "{}"}
	if _, err := n.prepareSource(c, row, selection, npString(t, npTestCandidate(t, first)["description"], "old candidate description")); err == nil {
		t.Fatal("old candidate retained eligibility")
	}
	selection.ExpectedContextVersion = 3
	if _, err := n.prepareSource(c, row, selection, npString(t, latest["description"], "candidate description")); err == nil {
		t.Fatal("old candidate accepted with a forged latest context version")
	}
	selection.Fields["description"] = npFieldSelection{CandidateID: npString(t, latest["id"], "candidate id"), RequestedMode: "candidate_sources", Reviewed: true}
	if _, err := n.prepareSource(c, row, selection, npString(t, latest["description"], "candidate description")+"人工变化"); err == nil {
		t.Fatal("manual edit falsely inherited candidate sources")
	}
	pack, prepErr := n.prepareSource(c, row, selection, npString(t, latest["description"], "candidate description"))
	if prepErr != nil || len(pack.Sources) != 2 {
		t.Fatal("valid latest candidate rejected", prepErr)
	}
	n.finishSource(pack, false)
	if err := db.Table("auth_token_sessions").Where("user_id = ?", 7).Update("access_revoked_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	code, _ = npCall(t, r, token, "GET", "/contexts/"+id, nil)
	if code != 401 {
		t.Fatalf("revoked access read status %d", code)
	}
}

func TestNPContextExpiryAndChangedDraft(t *testing.T) {
	n, r, token, db := npContextFixture(t)
	code, out := npCall(t, r, token, "POST", "/contexts", map[string]interface{}{"intake_id": "intake-rev", "expected_revision": "legacy-intake-rev"})
	id := npString(t, npData(t, code, out)["id"], "context id")
	n.mu.Lock()
	n.contexts[id].Touched = time.Now().Add(-31 * time.Minute)
	n.mu.Unlock()
	code, _ = npCall(t, r, token, "GET", "/contexts/"+id, nil)
	if code != 409 {
		t.Fatal("idle context read succeeded")
	}
	code, out = npCall(t, r, token, "POST", "/contexts", map[string]interface{}{"intake_id": "intake-rev", "expected_revision": "legacy-intake-rev"})
	id = npString(t, npData(t, code, out)["id"], "context id")
	stampDraftRevision(t, db, "new-revision")
	code, _ = npCall(t, r, token, "GET", "/contexts/"+id, nil)
	if code != 409 {
		t.Fatal("changed object still delivered applicable candidate")
	}
}

func TestNPContextEndReleasesExpiryTimer(t *testing.T) {
	n, r, token, _ := npContextFixture(t)
	code, out := npCall(t, r, token, "POST", "/contexts", map[string]interface{}{"intake_id": "intake-rev", "expected_revision": "legacy-intake-rev"})
	id := npString(t, npData(t, code, out)["id"], "context id")
	n.mu.Lock()
	prior := n.contexts[id]
	n.mu.Unlock()
	code, out = npCall(t, r, token, "DELETE", "/contexts/"+id, map[string]interface{}{"expected_context_version": 1})
	npData(t, code, out)
	n.mu.Lock()
	_, present := n.contexts[id]
	n.mu.Unlock()
	if present {
		t.Fatal("ended context retained")
	}
	wasActive := prior.timer.Reset(time.Hour)
	prior.timer.Stop()
	if wasActive {
		t.Fatal("ended context retained its expiry timer")
	}
}
