//go:build np_m1_pg && np_intake_number_pg

package m1_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"law-oa-go/internal/config"
	"law-oa-go/internal/database"
	"law-oa-go/internal/middleware"
	"law-oa-go/internal/models"
	"law-oa-go/internal/router"
)

type createResponse struct {
	Status int
	Data   struct {
		ID, Revision string
		Code         string `json:"intake_code"`
		Replay       bool   `json:"idempotent_replay"`
	}
}

func nativePost(ctx context.Context, url, token, key, title string) (createResponse, error) {
	var r createResponse
	body, err := json.Marshal(map[string]any{"title": title, "materials": []map[string]string{{"name": "synthetic checklist"}}})
	if err != nil {
		return r, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/api/v1/case-intakes", bytes.NewReader(body))
	if err != nil {
		return r, err
	}
	req.GetBody = nil // One network attempt per call, including a dropped response.
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", key)
	client := http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return r, err
	}
	defer resp.Body.Close()
	r.Status = resp.StatusCode
	err = json.NewDecoder(resp.Body).Decode(&r)
	return r, err
}

func TestNativeIntakeNumberPG(t *testing.T) {
	dsn := os.Getenv("NP_NUMBERING_PG_DSN")
	require.NotEmpty(t, dsn, "requires a fresh dedicated PG database")
	raw, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer raw.Close()
	var safe bool
	require.NoError(t, raw.QueryRow("SELECT current_user='np_numbering' AND current_database() ~ '^npnumtest_[a-z0-9_]+$' AND to_regclass('public.case_intakes') IS NULL").Scan(&safe))
	require.True(t, safe, "only disposable empty test databases are supported")
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), DisableForeignKeyConstraintWhenMigrating: true, SkipDefaultTransaction: true})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, database.BootstrapProductionSchema(db))
	for _, file := range []string{"000042_case_intake_idempotency.up.sql", "000086_narrow_pilot.up.sql"} {
		content, err := os.ReadFile(filepath.Join("..", "..", "..", "migrations", file))
		require.NoError(t, err)
		_, err = raw.Exec(string(content))
		require.NoError(t, err)
	}
	var valid bool
	require.NoError(t, raw.QueryRow("SELECT indisunique AND indisvalid AND indisready FROM pg_index WHERE indexrelid='idx_case_intakes_idempotency_key'::regclass").Scan(&valid))
	require.True(t, valid)
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("JWT_SECRET", uuid.NewString())
	t.Setenv("DB_DRIVER", "postgres")
	u := models.User{Username: "numbering", Name: "Synthetic Lawyer", Email: "numbering@example.test", Password: "unused", Role: "lawyer", Status: "active"}
	require.NoError(t, db.Create(&u).Error)
	cfg, err := config.Load()
	require.NoError(t, err)
	middleware.InitJWT(cfg)
	token, _, err := middleware.GenerateToken(u.ID, u.Username, u.Role)
	require.NoError(t, err)
	registerIntakeTestSession(t, db, u.ID, token)
	app := gin.New()
	require.NoError(t, router.Init(app, db, nil))
	server := httptest.NewServer(app)
	defer server.Close()
	post := func(t *testing.T, key string) createResponse {
		t.Helper()
		r, err := nativePost(t.Context(), server.URL, token, key, key)
		require.NoError(t, err)
		return r
	}
	count := func(t *testing.T, q string, args ...any) int {
		t.Helper()
		var n int
		require.NoError(t, raw.QueryRow(q, args...).Scan(&n))
		return n
	}
	checkRow := func(t *testing.T, key string, r createResponse) {
		t.Helper()
		var id, code, revision string
		require.NoError(t, raw.QueryRow("SELECT id,intake_code,metadata->>'draft_revision' FROM case_intakes WHERE idempotency_key=$1", key).Scan(&id, &code, &revision))
		require.NotEmpty(t, r.Data.Revision)
		require.Equal(t, r.Data.ID, id)
		require.Equal(t, r.Data.Code, code)
		require.Equal(t, r.Data.Revision, revision)
		require.Equal(t, 1, count(t, "SELECT count(*) FROM case_intakes WHERE title=$1", key))
		require.Equal(t, 1, count(t, "SELECT count(*) FROM case_materials WHERE intake_id=$1", id))
	}
	replay := func(t *testing.T, key string, original createResponse) {
		t.Helper()
		r := post(t, key)
		require.Equal(t, 200, r.Status)
		require.True(t, r.Data.Replay)
		require.Equal(t, original.Data.ID, r.Data.ID)
		require.Equal(t, original.Data.Code, r.Data.Code)
		require.Equal(t, original.Data.Revision, r.Data.Revision)
		checkRow(t, key, r)
	}
	old := post(t, "seed")
	require.Equal(t, 201, old.Status)
	// Model a pre-upgrade row with its original number and an attached material.
	old.Data.Code = "INT-20261125153045"
	_, err = raw.Exec("UPDATE case_intakes SET intake_code=$1 WHERE id=$2", old.Data.Code, old.Data.ID)
	require.NoError(t, err)
	checkRow(t, "seed", old)
	snapshot := func(t *testing.T) string {
		t.Helper()
		var row string
		require.NoError(t, raw.QueryRow("SELECT jsonb_build_array(to_jsonb(i),(SELECT jsonb_agg(to_jsonb(m) ORDER BY m.id) FROM case_materials m WHERE m.intake_id=i.id))::text FROM case_intakes i WHERE i.id=$1", old.Data.ID).Scan(&row))
		return row
	}
	original := snapshot(t)
	// Sequence writes survive rolled-back INSERTs. The first proposed number must
	// change on retry, otherwise the fixture keeps forcing the real unique conflict.
	_, err = raw.Exec(`
 CREATE SEQUENCE forced_once; CREATE SEQUENCE first_fingerprint MINVALUE 0;
 CREATE SEQUENCE forced_limit;
 CREATE FUNCTION numbering_gate() RETURNS trigger LANGUAGE plpgsql AS $$
 DECLARE collide boolean := false; fingerprint bigint;
 BEGIN
   IF NEW.title='retry-once' THEN
     fingerprint := hashtextextended(NEW.intake_code,0) & 9223372036854775807;
     IF nextval('forced_once')=1 THEN
       PERFORM setval('first_fingerprint',fingerprint); collide := true;
     ELSE
       collide := fingerprint=(SELECT last_value FROM first_fingerprint);
     END IF;
   ELSIF NEW.title='retry-limit' THEN
     PERFORM nextval('forced_limit'); collide := true;
   ELSIF NEW.title IN ('same-key','disconnect-pending') THEN
     PERFORM pg_advisory_xact_lock_shared(762914);
   END IF;
   IF collide THEN SELECT intake_code INTO STRICT NEW.intake_code FROM case_intakes WHERE title='seed'; END IF;
   RETURN NEW;
 END $$;
 CREATE TRIGGER numbering_probe BEFORE INSERT ON case_intakes FOR EACH ROW EXECUTE FUNCTION numbering_gate();`)
	require.NoError(t, err)
	t.Run("PGCollisionRetry", func(t *testing.T) {
		r := post(t, "retry-once")
		require.Equal(t, 201, r.Status)
		require.NotEqual(t, old.Data.Code, r.Data.Code)
		checkRow(t, "retry-once", r)
		require.Equal(t, 2, count(t, "SELECT last_value FROM forced_once"))
		require.Equal(t, original, snapshot(t))
	})
	t.Run("PGCollisionLimit", func(t *testing.T) {
		before := count(t, "SELECT count(*) FROM case_materials")
		r := post(t, "retry-limit")
		require.Equal(t, 500, r.Status)
		require.Empty(t, r.Data.ID)
		require.Equal(t, 4, count(t, "SELECT last_value FROM forced_limit"))
		require.Zero(t, count(t, "SELECT count(*) FROM case_intakes WHERE title='retry-limit' OR idempotency_key='retry-limit'"))
		require.Equal(t, before, count(t, "SELECT count(*) FROM case_materials"))
		require.Equal(t, original, snapshot(t))
	})
	type outcome struct {
		r   createResponse
		err error
		key string
	}
	wave := func(t *testing.T, shared bool) <-chan outcome {
		t.Helper()
		out := make(chan outcome, 12)
		start := time.Now().Truncate(time.Second).Add(time.Second + 150*time.Millisecond)
		for i := 0; i < 12; i++ {
			key := fmt.Sprintf("different-%02d", i)
			if shared {
				key = "same-key"
			}
			go func(key string) {
				time.Sleep(time.Until(start))
				r, err := nativePost(t.Context(), server.URL, token, key, key)
				out <- outcome{r, err, key}
			}(key)
		}
		return out
	}
	blockInserts := func(t *testing.T) *sql.Tx {
		t.Helper()
		tx, err := raw.BeginTx(t.Context(), nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = tx.Rollback() })
		_, err = tx.Exec("SELECT pg_advisory_xact_lock(762914)")
		require.NoError(t, err)
		return tx
	}
	waitFor := func(t *testing.T, n int) {
		t.Helper()
		require.Eventually(t, func() bool {
			var waiting int
			err := raw.QueryRowContext(t.Context(), "SELECT count(*) FROM pg_locks WHERE locktype='advisory' AND database=(SELECT oid FROM pg_database WHERE datname=current_database()) AND objid=762914 AND NOT granted").Scan(&waiting)
			return err == nil && waiting == n
		}, 10*time.Second, 10*time.Millisecond)
	}
	t.Run("DistinctKeysSameSecond", func(t *testing.T) {
		out := wave(t, false)
		codes := map[string]bool{}
		second := ""
		for i := 0; i < 12; i++ {
			o := <-out
			require.NoError(t, o.err)
			require.Equal(t, 201, o.r.Status)
			code := o.r.Data.Code
			require.GreaterOrEqual(t, len(code), 18)
			if second == "" {
				second = code[:18]
			}
			require.True(t, strings.HasPrefix(code, second))
			require.False(t, codes[code])
			codes[code] = true
			checkRow(t, o.key, o.r)
		}
	})
	t.Run("ConcurrentSameKey", func(t *testing.T) {
		held := blockInserts(t)
		out := wave(t, true)
		waitFor(t, 12)
		require.NoError(t, held.Commit())
		created := 0
		var first createResponse
		for i := 0; i < 12; i++ {
			o := <-out
			require.NoError(t, o.err)
			if o.r.Status == 201 {
				created++
				require.False(t, o.r.Data.Replay)
			} else {
				require.Equal(t, 200, o.r.Status)
				require.True(t, o.r.Data.Replay)
			}
			if i == 0 {
				first = o.r
			}
			require.Equal(t, first.Data.ID, o.r.Data.ID)
			require.Equal(t, first.Data.Code, o.r.Data.Code)
			require.Equal(t, first.Data.Revision, o.r.Data.Revision)
		}
		require.Equal(t, 1, created)
		checkRow(t, "same-key", first)
	})
	t.Run("DisconnectBeforeCommit", func(t *testing.T) {
		held := blockInserts(t)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := nativePost(ctx, server.URL, token, "disconnect-pending", "disconnect-pending")
			done <- err
		}()
		waitFor(t, 1)
		cancel()
		require.ErrorIs(t, <-done, context.Canceled)
		waitFor(t, 0)
		require.NoError(t, held.Commit())
		require.Zero(t, count(t, "SELECT count(*) FROM case_intakes WHERE title='disconnect-pending'"))
		r := post(t, "disconnect-pending")
		require.Equal(t, 201, r.Status)
		replay(t, "disconnect-pending", r)
	})
	t.Run("DisconnectAfterCommit", func(t *testing.T) {
		u, err := url.Parse(server.URL)
		require.NoError(t, err)
		proxy := httputil.NewSingleHostReverseProxy(u)
		upstream := make(chan createResponse, 1)
		proxy.ModifyResponse = func(resp *http.Response) error {
			defer resp.Body.Close()
			var r createResponse
			r.Status = resp.StatusCode
			if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
				return err
			}
			upstream <- r
			return errors.New("drop synthetic client response")
		}
		proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) { panic(http.ErrAbortHandler) }
		dropped := httptest.NewServer(proxy)
		defer dropped.Close()
		_, err = nativePost(t.Context(), dropped.URL, token, "disconnect-committed", "disconnect-committed")
		require.Error(t, err)
		var r createResponse
		select {
		case r = <-upstream:
		case <-time.After(3 * time.Second):
			t.Fatal("missing committed upstream response")
		}
		require.Equal(t, 201, r.Status)
		checkRow(t, "disconnect-committed", r)
		replay(t, "disconnect-committed", r)
	})
	require.Equal(t, original, snapshot(t))
}
