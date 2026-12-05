//go:build np_m1_pg

package m1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"law-oa-go/internal/handlers"
	"law-oa-go/internal/middleware"
	"law-oa-go/internal/models"
	"law-oa-go/internal/repositories"
	"law-oa-go/internal/security"
	"law-oa-go/internal/services"
)

// Both completions are paused inside the production detector before a native edit
// and a source-linked strict save. All four protected relations are compared in PG.
func TestM3ConflictCompletionAfterSourceSave(t *testing.T) {
	for _, mode := range []string{"sync", "async"} {
		t.Run(mode, func(t *testing.T) {
			db := isolatedDB(t)
			f := seedConflictPGFixture(t, db, true, "")
			t.Setenv("NP_ASSISTANT_ACTORS", fmt.Sprint(f.userID))
			router, token := nativePartyRouter(t, db, f)
			registerIntakeTestSession(t, db, f.userID, token)
			exec := func(sql string, args ...any) {
				t.Helper()
				if err := db.Exec(sql, args...).Error; err != nil {
					t.Fatal(err)
				}
			}
			cipher, digest, err := security.ProtectIdentityNumber("SYNTHETIC-M3-" + f.intakeID)
			if err != nil {
				t.Fatal(err)
			}
			exec("UPDATE clients SET identity_type='SOCIAL_CREDIT_CODE',identity_number_ciphertext=?,identity_number_digest=? WHERE id=?", cipher, digest, f.clientID)
			exec("INSERT INTO case_intake_parties(intake_id,party_role,entity_type,entity_name,identity_type,identity_number_ciphertext,identity_number_digest) VALUES (?,'opposing_party','LEGAL_PERSON','Synthetic M3 opponent','SOCIAL_CREDIT_CODE',?,?)", f.intakeID, cipher, digest)
			exec("UPDATE case_intakes SET status='draft',metadata=jsonb_set(metadata,'{subject_case_id}',to_jsonb(?::text)) WHERE id=?", f.caseID, f.intakeID)
			path := "/api/v1/case-intakes/" + f.intakeID
			request := func(method, path string, input any) map[string]any {
				t.Helper()
				body, err := json.Marshal(input)
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest(method, path, bytes.NewReader(body))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Idempotency-Key", uuid.NewString())
				req.Header.Set("X-Intake-Revision", f.revision)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				var out struct {
					Data  map[string]any
					Error struct{ Code string }
				}
				if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
					t.Fatalf("%s %s status=%d code=%s err=%v", method, path, w.Code, out.Error.Code, err)
				}
				return out.Data
			}
			confirmed := request("POST", path+"/facts-confirmation", map[string]any{})
			f.revision = confirmed["revision"].(string)
			repo := repositories.NewConflictRepository(db, nil)
			gate := gatedRiskAssessor{RiskAssessor: services.NewRiskAssessor(nil, nil), started: make(chan struct{}), resume: make(chan struct{})}
			engine := services.NewConflictDetectionService(repo, gate, repositories.NewUserRepository(db), repositories.NewClientRepository(db), repositories.NewCaseRepository(db))
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			async := services.NewAsyncConflictCheckService(repo, engine)
			var taskID string
			result := make(chan *httptest.ResponseRecorder, 1)
			if mode == "sync" {
				h := handlers.NewDemoAggregateHandler(db)
				h.SetConflictDetectionService(engine)
				h.SetAuthorizationService(services.NewAuthorizationService(repositories.NewCaseRepository(db), repositories.NewClientRepository(db), repositories.NewUserRepository(db), repositories.NewDocumentRepository(db)))
				g := gin.New()
				g.POST("/intakes/:id/check", middleware.AuthMiddleware(), h.StartIntakeConflictCheck)
				req := httptest.NewRequest("POST", "/intakes/"+f.intakeID+"/check", nil).WithContext(ctx)
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("X-Intake-Revision", f.revision)
				go func() { w := httptest.NewRecorder(); g.ServeHTTP(w, req); result <- w }()
			} else {
				task, err := async.CreateTask(ctx, &models.ConflictCheckRequest{IntakeID: f.intakeID, IntakeRevision: f.revision, SubjectCaseID: f.caseID, ClientID: f.clientID, ClientType: "COMPANY", ClientName: "Synthetic client", CaseName: "Synthetic M3 intake", CaseType: "civil", OtherParties: []string{"Synthetic M3 opponent"}, UserID: fmt.Sprint(f.userID)})
				if err != nil {
					t.Fatal(err)
				}
				taskID = task.CheckID
			}
			released := false
			defer func() {
				if !released {
					close(gate.resume)
				}
			}()
			select {
			case <-gate.started:
			case w := <-result:
				t.Fatalf("sync check exited before edit: %d %s", w.Code, w.Body.String())
			case <-ctx.Done():
				t.Fatal("formal detector did not start")
			}
			rev, state, _, _ := conflictPGIntakeState(t, db, f.intakeID)
			if rev != f.revision || state != "lawyer_facts_confirmed" {
				t.Fatal("start changed input")
			}
			edit := request("PUT", path, map[string]any{"expected_revision": rev, "title": "New synthetic facts"})
			nativeRev := edit["revision"].(string)
			if nativeRev == rev || edit["status"] != "draft" {
				t.Fatal("native edit did not invalidate confirmation")
			}
			work := request("POST", "/api/v1/case-intake-assist/contexts", map[string]any{"intake_id": f.intakeID, "expected_revision": nativeRev})
			turn := request("POST", "/api/v1/case-intake-assist/contexts/"+work["id"].(string)+"/turns", map[string]any{"expected_context_version": 1, "request_id": uuid.NewString(), "text": "Synthetic M3 updated facts."})
			candidate := turn["candidate"].(map[string]any)
			selection := map[string]any{"context_id": work["id"], "expected_context_version": turn["context_version"], "fields": map[string]any{"description": map[string]any{"candidate_id": candidate["id"], "requested_mode": "candidate_sources", "reviewed": true}}}
			saved := request("PUT", path, map[string]any{"expected_revision": nativeRev, "changed_fields": []string{"description"}, "description": candidate["description"], "source_selection": selection})
			if saved["revision"] == nativeRev || saved["source_revision"] != saved["revision"] || saved["state"] != "committed" {
				t.Fatal("missing source-linked receipt")
			}
			snapshot := func() string {
				t.Helper()
				var row string
				err := db.Raw(`SELECT jsonb_build_array(to_jsonb(i),to_jsonb(c),to_jsonb(s),to_jsonb(w))::text
                    FROM case_intakes i JOIN cases c ON c.id=?
                    JOIN case_intake_source_snapshots s ON s.intake_id=i.id AND s.saved_revision=i.metadata->>'np_description_source_revision'
                    JOIN case_intake_write_requests w ON w.intake_id=i.id AND w.source_revision=s.saved_revision
                    WHERE i.id=? AND i.status='draft' AND i.metadata->>'draft_revision'=? AND w.request_id=?`, f.caseID, f.intakeID, saved["revision"], saved["request_id"]).Scan(&row).Error
				if err != nil || row == "" {
					t.Fatalf("missing linked rows: %v", err)
				}
				return row
			}
			before := snapshot()
			close(gate.resume)
			released = true
			if mode == "sync" {
				select {
				case w := <-result:
					if w.Code != 409 || !strings.Contains(w.Body.String(), "INTAKE_DRAFT_REVISION_CONFLICT") {
						t.Fatalf("unexpected sync completion %d", w.Code)
					}
				case <-ctx.Done():
					t.Fatal("no sync receipt")
				}
			} else {
				for {
					rec, err := repo.GetCheckRecord(ctx, taskID)
					if err != nil || rec == nil {
						t.Fatal("missing async record", err)
					}
					if rec.CheckStatus == services.ConflictTaskStatusFailed && strings.Contains(fmt.Sprint(rec.CheckResult["error"]), repositories.ErrIntakeRevisionConflict.Error()) {
						break
					}
					if rec.CheckStatus != services.ConflictTaskStatusRunning {
						t.Fatalf("unexpected async terminal status %s", rec.CheckStatus)
					}
					select {
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					case <-time.After(10 * time.Millisecond):
					}
				}
			}
			if snapshot() != before {
				t.Fatal("late check changed the intake, linked case, source or receipt")
			}
		})
	}
}

// Exercise the production HTTP routes and detector, including SQL errors from a
// degraded optional coverage source, with deterministic overlap at the detector.
func TestConflictPGNativeReadyRecheck(t *testing.T) {
	db := isolatedDB(t)
	f := seedConflictPGFixture(t, db, true, "")
	router, token := nativePartyRouter(t, db, f)
	registerIntakeTestSession(t, db, f.userID, token)
	path := "/api/v1/case-intakes/" + f.intakeID
	exec := func(query string, args ...any) {
		t.Helper()
		if err := db.Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	cipher, digest, err := security.ProtectIdentityNumber("SYNTHETIC-" + f.intakeID)
	if err != nil {
		t.Fatal(err)
	}
	exec("UPDATE clients SET identity_type='SOCIAL_CREDIT_CODE',identity_number_ciphertext=?,identity_number_digest=? WHERE id=?", cipher, digest, f.clientID)
	exec("INSERT INTO case_intake_parties(intake_id,party_role,entity_type,entity_name,identity_type,identity_number_ciphertext,identity_number_digest) VALUES (?,'opposing_party','LEGAL_PERSON','Synthetic recheck opponent','SOCIAL_CREDIT_CODE',?,?)", f.intakeID, cipher, digest)
	exec("UPDATE case_intakes SET metadata=jsonb_set(metadata,'{subject_case_id}',to_jsonb(?::text)) WHERE id=?", f.caseID, f.intakeID)

	// Route only this fixture's optional scope reads to an absent table.
	var missingScope atomic.Int32
	if err := db.Callback().Query().Before("gorm:query").Register("fixture:missing_scope", func(tx *gorm.DB) {
		if tx.Statement.Table == "conflict_search_scopes" {
			tx.Statement.Table = "fixture_missing_conflict_scopes"
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Callback().Query().After("gorm:query").Register("fixture:observe_missing_scope", func(tx *gorm.DB) {
		var pgErr *pgconn.PgError
		if tx.Statement.Table == "fixture_missing_conflict_scopes" && errors.As(tx.Error, &pgErr) && pgErr.Code == "42P01" {
			missingScope.Add(1)
		}
	}); err != nil {
		t.Fatal(err)
	}

	send := func(r http.Handler, method, url, rev, prev, body, auth string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+auth)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Intake-Revision", rev)
		req.Header.Set("X-Previous-Check-Id", prev)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	data := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		var reply struct {
			Data  map[string]any
			Error struct{ Code string }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || w.Code != status {
			t.Fatalf("HTTP %d want %d, error=%s, decode=%v", w.Code, status, reply.Error.Code, err)
		}
		return reply.Data
	}
	history := func() []any {
		t.Helper()
		return data(send(router, "GET", path+"/conflict-history", "", "", "", token), 200)["records"].([]any)
	}
	if len(history()) != 0 {
		t.Fatal("history must start empty")
	}
	first := data(send(router, "POST", path+"/conflict-check", "", "", "{}", token), 200) // legacy first call without version headers
	firstID := first["taskId"].(string)
	ready := first["revision"].(string)
	checkRow := func(id string) string {
		t.Helper()
		var raw string
		if err := db.Raw("SELECT to_jsonb(r)::text FROM conflict_check_records r WHERE check_id=?", id).Scan(&raw).Error; err != nil || raw == "" {
			t.Fatal("missing receipt", err)
		}
		return raw
	}
	original := checkRow(firstID)
	count := func() int64 {
		t.Helper()
		var n int64
		if err := db.Table("conflict_check_records").Where("search_parameters->>'intakeId'=?", f.intakeID).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count() != 1 || missingScope.Load() == 0 {
		t.Fatal("first legacy run did not survive a real missing-table error")
	}
	for _, bad := range [][2]string{{ready, ""}, {ready, "wrong"}, {"", firstID}, {f.revision, firstID}} {
		data(send(router, "POST", path+"/conflict-check", bad[0], bad[1], "{}", token), 409)
	}
	data(send(router, "POST", path+"/facts-confirmation", ready, "", "{}", token), 409)
	if count() != 1 {
		t.Fatal("invalid recheck ran detector")
	}
	foreign := seedConflictPGFixture(t, db, false, "")
	foreignToken, _, err := middleware.GenerateToken(foreign.userID, "other", "lawyer")
	if err != nil {
		t.Fatal(err)
	}
	registerIntakeTestSession(t, db, foreign.userID, foreignToken)
	data(send(router, "GET", path+"/conflict-history", "", "", "", foreignToken), 403)
	data(send(router, "POST", path+"/conflict-check", ready, firstID, "{}", foreignToken), 403)

	runPaused := func(rev, prev string, during func(), want int) map[string]any {
		t.Helper()
		gate := gatedRiskAssessor{RiskAssessor: services.NewRiskAssessor(nil, nil), started: make(chan struct{}), resume: make(chan struct{})}
		h := handlers.NewDemoAggregateHandler(db)
		h.SetAuthorizationService(services.NewAuthorizationService(repositories.NewCaseRepository(db), repositories.NewClientRepository(db), repositories.NewUserRepository(db), repositories.NewDocumentRepository(db)))
		h.SetConflictDetectionService(services.NewConflictDetectionService(repositories.NewConflictRepository(db, nil), gate, repositories.NewUserRepository(db), repositories.NewClientRepository(db), repositories.NewCaseRepository(db)))
		g := gin.New()
		g.POST("/api/v1/case-intakes/:id/conflict-check", middleware.AuthMiddleware(), h.StartIntakeConflictCheck)
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- send(g, "POST", path+"/conflict-check", rev, prev, "{}", token) }()
		var release sync.Once
		resume := func() { release.Do(func() { close(gate.resume) }) }
		defer resume()
		select {
		case <-gate.started:
		case w := <-done:
			t.Fatalf("detector returned early: HTTP %d", w.Code)
		case <-time.After(12 * time.Second):
			t.Fatal("detector did not reach gate")
		}
		during()
		resume()
		select {
		case w := <-done:
			return data(w, want)
		case <-time.After(12 * time.Second):
			t.Fatal("detector did not finish")
		}
		return nil
	}
	errorsBefore := missingScope.Load()
	second := runPaused(ready, firstID, func() {
		data(send(router, "POST", path+"/conflict-check", ready, firstID, "{}", token), 409)
		if count() != 1 || len(history()) != 1 {
			t.Fatal("duplicate or in-flight receipt visible")
		}
	}, 200)
	secondID := second["taskId"].(string)
	next := second["revision"].(string)
	if secondID == firstID || next == ready || count() != 2 || checkRow(firstID) != original || missingScope.Load() <= errorsBefore {
		t.Fatal("recheck failed to create exactly one independent receipt under degraded coverage")
	}
	if rev, state, id, _ := conflictPGIntakeState(t, db, f.intakeID); rev != next || state != "conflict_ready" || id != secondID || conflictPGCaseCheckID(t, db, f.caseID) != secondID {
		t.Fatal("wrong committed revision or pointer")
	}
	rows := history()
	if len(rows) != 2 {
		t.Fatalf("want two linked receipts, got %d", len(rows))
	}
	for i, expected := range [][2]string{{secondID, ready}, {firstID, f.revision}} {
		row := rows[i].(map[string]any)
		if row["check_id"] != expected[0] || row["intake_revision"] != expected[1] || row["status"] != "COMPLETED" || row["is_current"] != (i == 0) || row["decision"] != "REVIEW_REQUIRED" || row["coverage_status"] != "COVERAGE_LIMITED" || len(row) != 7 {
			t.Fatalf("wrong history projection at %d", i)
		}
		result := data(send(router, "GET", "/api/v1/conflict/tasks/"+expected[0]+"/result", "", "", "", token), 200)
		if result["task"].(map[string]any)["checkId"] != expected[0] || result["result"].(map[string]any)["checkId"] != expected[0] {
			t.Fatal("receipt resolved to a different run")
		}
	}
	data(send(router, "POST", path+"/conflict-check", ready, firstID, "{}", token), 409)
	runPaused(next, secondID, func() {
		data(send(router, "PUT", path, "", "", fmt.Sprintf(`{"expected_revision":%q,"title":"Changed synthetic facts"}`, next), token), 200)
	}, 409)
	if count() != 2 || len(history()) != 2 || checkRow(firstID) != original || conflictPGCaseCheckID(t, db, f.caseID) != secondID {
		t.Fatal("late result escaped rollback")
	}
}
