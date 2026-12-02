package router

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"law-oa-go/internal/config"
	"law-oa-go/internal/database"
	"law-oa-go/internal/middleware"
	"law-oa-go/internal/models"
	"net/http/httptest"
	"os"
	"testing"
)

func TestDependencyCandidatePG(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.Host != "127.0.0.1" || cfg.Database.Database != "np_first_slice_dev" || cfg.Database.Username != "np_m1" {
		t.Fatal("unexpected fixture database")
	}
	db, err := database.InitWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err = db.Exec("CREATE TABLE dep_probe(value integer PRIMARY KEY)").Error; err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("fixture rollback")
	for _, n := range []int{11, 22} {
		err = db.Transaction(func(tx *gorm.DB) error {
			if e := tx.Exec("INSERT INTO dep_probe(value) VALUES (?)", n).Error; e != nil {
				return e
			}
			if n == 22 {
				return rollback
			}
			return nil
		})
		if (n == 11 && err != nil) || (n == 22 && !errors.Is(err, rollback)) {
			t.Fatal(err)
		}
	}
	var vals []int
	if e := db.Raw("SELECT value FROM dep_probe ORDER BY value").Scan(&vals).Error; e != nil || len(vals) != 1 || vals[0] != 11 {
		t.Fatal("transaction postcondition", e, vals)
	}
	middleware.InitJWT(cfg)
	gin.SetMode(gin.ReleaseMode)
	app := gin.New()
	if err := Init(app, db, nil); err != nil {
		t.Fatal(err)
	}
	secret := os.Getenv("NP_FIXTURE_PASSWORD")
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	u := models.User{Name: "Synthetic Lawyer", Username: "dep_probe", Role: "lawyer", Status: "active", Email: "dep_probe@example.test", Password: string(hash)}
	if e := db.Create(&u).Error; e != nil {
		t.Fatal(e)
	}
	call := func(method, path string, body map[string]string, token string, want int) []byte {
		data, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp := httptest.NewRecorder()
		app.ServeHTTP(resp, req)
		if resp.Code != want {
			t.Fatalf("%s %s: got %d want %d", method, path, resp.Code, want)
		}
		return resp.Body.Bytes()
	}
	login := func() string {
		data := call("POST", "/api/v1/auth/login", map[string]string{"email": u.Email, "password": secret}, "", 200)
		var v struct{ Data struct{ Token string } }
		if e := json.Unmarshal(data, &v); e != nil || v.Data.Token == "" {
			t.Fatal("missing access token", e)
		}
		c, e := middleware.ValidateToken(v.Data.Token)
		if e != nil || c.UserID != u.ID || c.Role != u.Role {
			t.Fatal("invalid identity")
		}
		return v.Data.Token
	}
	path := fmt.Sprintf("/api/v1/auth/devices/%d", u.ID)
	call("POST", "/api/v1/auth/login", map[string]string{"email": u.Email, "password": "incorrect-fixture-value"}, "", 401)
	token := login()
	call("GET", path, nil, token, 200)
	call("POST", "/api/v1/auth/logout", map[string]string{"token": token}, token, 200)
	call("GET", path, nil, token, 401)
	fresh := login()
	call("GET", path, nil, fresh, 200)
	var revoked int64
	if e := db.Model(&models.AuthTokenSession{}).Where("user_id = ? AND (access_revoked_at IS NOT NULL OR revoked_at IS NOT NULL)", u.ID).Count(&revoked).Error; e != nil || revoked != 1 {
		t.Fatal("revoked row count", revoked, e)
	}
	t.Log("PG_AUTH_OK invalid_login=401 login=200 protected=200 logout=200 old=401 fresh=200 revoked_rows=1 commit=1 rollback=0")
}
