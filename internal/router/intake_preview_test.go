package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"law-oa-go/internal/handlers"
	"law-oa-go/internal/middleware"
)

func TestIntakePreviewRouteRequiresSession(t *testing.T) {
	r := gin.New()
	registerIntakeRoutes(r.Group("/api/v1", middleware.IntakeNoStore, middleware.AuthMiddleware()), &handlers.DemoAggregateHandler{}, &handlers.NarrowPilotHandler{})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/case-intake-assist/intake-preview", nil))
	if w.Code != http.StatusUnauthorized || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("route status %d, cache %q", w.Code, w.Header().Get("Cache-Control"))
	}
}
