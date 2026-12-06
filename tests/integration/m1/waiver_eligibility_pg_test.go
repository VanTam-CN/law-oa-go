//go:build np_m1_pg

package m1_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"law-oa-go/internal/middleware"
	"law-oa-go/internal/models"
)

type waiverHTTPFixture struct {
	db     *gorm.DB
	server *httptest.Server
	conflictPGFixture
	task, approval, ownerToken, officerToken, approverToken string
	officer, approver                                       models.User
}

type waiverResponse struct {
	Data    map[string]any
	Success bool
	Error   struct{ Code, Message, Details string }
}

func (f *waiverHTTPFixture) request(t *testing.T, token, method, route string, body any, status int, code string) map[string]any {
	t.Helper()
	payload, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(method, f.server.URL+"/api/v1"+route, bytes.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := f.server.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	var out waiverResponse
	decoder := json.NewDecoder(resp.Body)
	decoder.UseNumber()
	require.NoError(t, decoder.Decode(&out))
	t.Logf("%s %s -> %d %s", method, route, resp.StatusCode, out.Error.Code)
	// Keep checking durable state even when the old version erroneously accepts a request.
	assert.Equal(t, status, resp.StatusCode, "%s: %s %s", route, out.Error.Message, out.Error.Details)
	assert.Equal(t, code, out.Error.Code)
	assert.Equal(t, status < 400, out.Success)
	return out.Data
}

func (f *waiverHTTPFixture) taskRoute(suffix string) string {
	return "/conflict/tasks/" + f.task + "/" + suffix
}

func newWaiverHTTPFixture(t *testing.T, caseCoverage, coverage, opinion string) *waiverHTTPFixture {
	t.Helper()
	db := isolatedDB(t)
	task := "CCT_" + uuid.NewString()
	seed := seedConflictPGFixture(t, db, true, task)
	insertConflictPGRecord(t, db, seed, task, seed.revision)
	machine := map[string]any{"checkId": task, "hasConflict": true, "duration": json.Number(conflictPGBigPrecision), "decision": map[string]any{
		"status": "REVIEW_REQUIRED", "coverageStatus": coverage, "requiresManualReview": true,
		"recommendation": "Synthetic indirect relationship requires independent assessment.",
		"coverageNotice": "Synthetic archive scope: " + coverage, "ruleCodes": []string{"AFFILIATE_RELATIONSHIP"}},
		"riskAssessment": map[string]any{"overallRisk": "MEDIUM", "riskReason": "Indirect relationship only"},
		"evidence":       []map[string]any{{"archiveSequence": json.Number(conflictPGBigPrecision)}}}
	raw, err := json.Marshal(machine)
	require.NoError(t, err)
	require.NoError(t, db.Exec("UPDATE conflict_check_records SET has_conflict=true, risk_level='MEDIUM', check_result=?::json WHERE check_id=?", string(raw), task).Error)
	require.NoError(t, db.Exec("UPDATE cases SET conflict_coverage_status=? WHERE id=?", caseCoverage, seed.caseID).Error)
	var persisted struct{ CaseCoverage, ReceiptCoverage string }
	require.NoError(t, db.Raw(`SELECT c.conflict_coverage_status AS case_coverage, r.check_result#>>'{decision,coverageStatus}' AS receipt_coverage
	FROM cases c JOIN conflict_check_records r ON r.check_id=c.conflict_check_id WHERE c.id=?`, seed.caseID).Scan(&persisted).Error)
	require.Equal(t, caseCoverage, persisted.CaseCoverage)
	require.Equal(t, coverage, persisted.ReceiptCoverage)
	t.Logf("PG case coverage=%s receipt coverage=%s", persisted.CaseCoverage, persisted.ReceiptCoverage)
	var linked int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM cases c JOIN conflict_check_records r ON c.conflict_check_id=r.check_id AND c.id::text=r.search_parameters->>'subjectCaseId' WHERE r.check_id=? AND c.lawyer_id=?`, task, seed.userID).Scan(&linked).Error)
	require.EqualValues(t, 1, linked)
	router, _ := nativePartyRouter(t, db, seed)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	account := func(role, name string) models.User {
		t.Helper()
		user := models.User{Username: role + "-" + uuid.NewString()[:12], Name: name, Email: uuid.NewString() + "@qa.invalid", Password: "disabled-synthetic", Role: role, Status: "active"}
		require.NoError(t, db.Create(&user).Error)
		return user
	}
	session := func(user models.User) string {
		t.Helper()
		token, _, err := middleware.GenerateToken(user.ID, user.Username, user.Role)
		require.NoError(t, err)
		registerIntakeTestSession(t, db, user.ID, token)
		return token
	}
	var lawyer models.User
	require.NoError(t, db.First(&lawyer, seed.userID).Error)
	officer := account("conflict_officer", "Synthetic conflict reviewer")
	approver := account("compliance", "Synthetic compliance approver")
	f := &waiverHTTPFixture{db: db, server: server, conflictPGFixture: seed, task: task,
		ownerToken: session(lawyer), officerToken: session(officer), approverToken: session(approver),
		officer: officer, approver: approver}
	app := f.request(t, f.ownerToken, "POST", f.taskRoute("approval"), map[string]string{"expected_subject_case_id": seed.caseID}, 200, "")
	require.NotEmpty(t, app["approval_id"])
	f.approval = app["approval_id"].(string)
	require.NoError(t, db.Table("approval_requests").Where("id=? AND applicant_id=? AND conflict_check_id=?", f.approval, fmt.Sprint(seed.userID), task).Count(&linked).Error)
	require.EqualValues(t, 1, linked)
	if opinion != "" {
		f.request(t, f.officerToken, "POST", f.taskRoute("reviewer-assignment"), map[string]any{"reviewer_id": officer.ID, "recusal_declared": true, "independence_reason": "Independent synthetic account"}, 200, "")
		f.request(t, f.officerToken, "POST", f.taskRoute("review"), map[string]string{"decision": opinion, "notes": waiverOpinionText}, 200, "")
	}
	// The signed business opinion stays with the conflict officer. The lawyer
	// submits the waiver only after a separate compliance approver is appointed.
	f.request(t, f.officerToken, "POST", f.taskRoute("reviewer-assignment"), map[string]any{
		"reviewer_id": approver.ID, "recusal_declared": true, "independence_reason": "Independent synthetic compliance approver",
	}, 200, "")
	return f
}

const waiverOpinionText = "Synthetic signed assessment: verify the affiliate relationship against the registered archive."

func (f *waiverHTTPFixture) createBody() map[string]any {
	return map[string]any{
		"conflict_check_id": f.task, "case_id": f.caseID, "client_id": f.clientID,
		"lawyer_id": fmt.Sprint(f.userID), "assigned_reviewer": fmt.Sprint(f.approver.ID),
		"rationale":           "Synthetic request for an indirect relationship",
		"proposed_conditions": []string{"Separate teams and document consent"},
	}
}

func (f *waiverHTTPFixture) checkPrecision(t *testing.T, stage string) string {
	t.Helper()
	var marker struct{ Search, Evidence string }
	require.NoError(t, f.db.Raw(`SELECT (search_parameters->'precision')::text AS search,
	    (check_result#>'{evidence,0,archiveSequence}')::text AS evidence
	    FROM conflict_check_records WHERE check_id=?`, f.task).Scan(&marker).Error)
	t.Logf("%s PG numeric tokens: search=%s evidence=%s", stage, marker.Search, marker.Evidence)
	assert.Equal(t, conflictPGBigPrecision, marker.Search)
	assert.Equal(t, conflictPGBigPrecision, marker.Evidence)
	return marker.Evidence
}

// Seed a legacy in-flight application directly: a fixed creation gate must not prevent
// the test from reaching the decision gate with an already persisted case and application.
func (f *waiverHTTPFixture) pending(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	require.NoError(t, f.db.Exec(`INSERT INTO waiver_applications
 (id,application_number,conflict_check_id,case_id,client_id,lawyer_id,waiver_type,waiver_category,conflict_summary,proposed_conditions,requested_effective_date,rationale,client_representative_name,requesting_lawyer_name,status,current_stage,assigned_reviewer,created_by)
 VALUES (?,?,?,?,?,?,'INFORMED_CONSENT','CLIENT_CONSENT','Synthetic risk','{"uses":["separate teams"]}',now(),'Synthetic prior request','Synthetic client','Synthetic lawyer','UNDER_REVIEW','COMPLIANCE_REVIEW',?,?)`, id, "WV-"+id, f.task, f.caseID, f.clientID, fmt.Sprint(f.userID), fmt.Sprint(f.approver.ID), fmt.Sprint(f.userID)).Error)
	return id
}

// Snapshot whole business rows, including legacy pending state and the independent review.
// Restrict inbox rows to this fixture's three accounts to detect stray notifications.
func (f *waiverHTTPFixture) snapshot(t *testing.T) string {
	t.Helper()
	var result string
	err := f.db.Raw(`WITH w AS (SELECT * FROM waiver_applications WHERE conflict_check_id=?)
 SELECT jsonb_build_object(
 'applications',(SELECT jsonb_agg(to_jsonb(w) ORDER BY id) FROM w),
 'decisions',(SELECT jsonb_agg(to_jsonb(d) ORDER BY d.id) FROM waiver_approval_records d JOIN w ON w.id=d.waiver_application_id),
 'inbox',(SELECT jsonb_agg(to_jsonb(i) ORDER BY i.id) FROM inbox_items i WHERE user_id IN (?,?,?)),
 'checks',(SELECT jsonb_build_array(to_jsonb(r), r.search_parameters::text, r.check_result::text, r.xmin::text) FROM conflict_check_records r WHERE check_id=?),
 'appointments',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM conflict_reviewer_assignments a WHERE check_id=?),
 'review',(SELECT jsonb_agg(to_jsonb(v) ORDER BY id) FROM conflict_reviews v WHERE check_id=?),
 'case',(SELECT to_jsonb(c) FROM cases c WHERE id=?),
 'approvals',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM approval_requests a WHERE conflict_check_id=?),
 'snapshots',(SELECT jsonb_agg(to_jsonb(s) ORDER BY id) FROM approval_snapshots s WHERE approval_request_id=?)
 )::text`, f.task, f.officer.ID, f.approver.ID, f.userID, f.task, f.task, f.task, f.caseID, f.task, f.approval).Scan(&result).Error
	require.NoError(t, err)
	require.NotEmpty(t, result)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(result)))
}

func TestWaiverEligibilityHTTP(t *testing.T) {
	var version string
	require.NoError(t, isolatedDB(t).Raw("SHOW server_version").Scan(&version).Error)
	t.Log("PostgreSQL", version)
	approve := map[string]string{"decision": "APPROVE", "decision_reason": "Synthetic independent determination"}
	for _, risk := range []struct {
		name, caseCoverage, coverage, opinion, code string
		entries                                     []string
	}{
		{"limited", "COMPLETE", "COVERAGE_LIMITED", "", "CONFLICT_COVERAGE_INCOMPLETE", []string{"task", "approval", "pending"}},
		{"insufficient", "COMPLETE", "COMPLETE", "insufficient_information", "CONFLICT_REVIEW_INSUFFICIENT", []string{"task", "approval", "pending"}},
		{"case_limited", "COVERAGE_LIMITED", "COMPLETE", "waiver_requested", "CONFLICT_COVERAGE_INCOMPLETE", []string{"task", "approval", "pending"}},
	} {
		for _, entry := range risk.entries {
			t.Run(risk.name+"/"+entry, func(t *testing.T) {
				f := newWaiverHTTPFixture(t, risk.caseCoverage, risk.coverage, risk.opinion)
				route, token, body := f.taskRoute("waiver"), f.ownerToken, any(f.createBody())
				switch entry {
				case "approval":
					route = "/approvals/" + f.approval + "/waiver-request"
				case "pending":
					route = "/waivers/" + f.pending(t) + "/decision"
					token = f.approverToken
					body = approve
				}
				before := f.snapshot(t)
				f.request(t, token, "POST", route, body, 409, risk.code)
				after := f.snapshot(t)
				t.Logf("PG business rows SHA256 before=%s after=%s", before, after)
				assert.Equal(t, before, after, "denied request changed business rows")
			})
		}
	}
	t.Run("approval_check_mismatch", func(t *testing.T) {
		f := newWaiverHTTPFixture(t, "COMPLETE", "COMPLETE", "waiver_requested")
		// Both tasks belong to the same lawyer. A 403 on someone else's case would
		// not demonstrate that the approval's authoritative receipt was checked.
		g := *f
		g.task = "CCT_" + uuid.NewString()
		require.NoError(t, f.db.Raw(`INSERT INTO cases(case_number,title,client_id,lawyer_id,case_type,status,conflict_check_id,conflict_coverage_status)
		    VALUES(?, 'Second synthetic case', ?, ?, 'civil', 'pending', ?, 'COMPLETE') RETURNING id::text`,
			uuid.NewString(), f.clientID, f.userID, g.task).Scan(&g.caseID).Error)
		insertConflictPGRecord(t, f.db, g.conflictPGFixture, g.task, g.revision)
		require.NoError(t, f.db.Exec(`UPDATE conflict_check_records SET has_conflict=true,check_result=(
		    SELECT (check_result::jsonb || jsonb_build_object('checkId',?::text))::json
		    FROM conflict_check_records WHERE check_id=?) WHERE check_id=?`, g.task, f.task, g.task).Error)
		before, other := f.snapshot(t), g.snapshot(t)
		f.request(t, f.ownerToken, "POST", "/approvals/"+f.approval+"/waiver-request", g.createBody(), 409, "WAIVER_APPROVAL_CHECK_MISMATCH")
		assert.Equal(t, before, f.snapshot(t))
		assert.Equal(t, other, g.snapshot(t))
	})
	t.Run("case_check_replaced", func(t *testing.T) {
		f := newWaiverHTTPFixture(t, "COMPLETE", "COMPLETE", "waiver_requested")
		current := *f
		current.task = "CCT_" + uuid.NewString()
		insertConflictPGRecord(t, f.db, current.conflictPGFixture, current.task, current.nextRevision)
		require.NoError(t, f.db.Exec(`UPDATE conflict_check_records SET check_result=json_build_object(
		    'checkId', check_id, 'decision',json_build_object('coverageStatus','COMPLETE'))
		    WHERE check_id=?`, current.task).Error)
		update := f.db.Exec("UPDATE cases SET conflict_check_id=? WHERE id=? AND conflict_check_id=?", current.task, f.caseID, f.task)
		require.NoError(t, update.Error)
		require.EqualValues(t, 1, update.RowsAffected)
		oldRows, currentRows := f.snapshot(t), current.snapshot(t)
		f.request(t, f.ownerToken, "POST", f.taskRoute("waiver"), f.createBody(), 409, "WAIVER_CASE_CHECK_MISMATCH")
		assert.Equal(t, oldRows, f.snapshot(t), "old receipt or business rows changed")
		assert.Equal(t, currentRows, current.snapshot(t), "current receipt or business rows changed")
	})
	t.Run("case_update_lock", func(t *testing.T) {
		f := newWaiverHTTPFixture(t, "COMPLETE", "COMPLETE", "waiver_requested")
		before := f.snapshot(t)
		holder := f.db.Begin()
		require.NoError(t, holder.Error)
		defer holder.Rollback()
		var lockedID string
		require.NoError(t, holder.Raw("SELECT id::text FROM cases WHERE id=? FOR NO KEY UPDATE", f.caseID).Scan(&lockedID).Error)
		require.Equal(t, f.caseID, lockedID)
		// A blocking implementation must fail the test before the holding
		// transaction releases the row. Never retry the HTTP request.
		client := f.server.Client()
		client.Timeout = 2 * time.Second
		started := time.Now()
		f.request(t, f.ownerToken, "POST", f.taskRoute("waiver"), f.createBody(), 409, "WAIVER_CASE_BUSY")
		elapsed := time.Since(started)
		t.Logf("HTTP returned in %s with case FOR NO KEY UPDATE still held", elapsed)
		assert.Less(t, elapsed, client.Timeout)
		after := f.snapshot(t)
		t.Logf("PG business rows SHA256 before=%s after=%s", before, after)
		assert.Equal(t, before, after)
	})
	t.Run("eligible", func(t *testing.T) {
		f := newWaiverHTTPFixture(t, "COMPLETE", "COMPLETE", "waiver_requested")
		pgSequence := f.checkPrecision(t, "before")
		original := f.request(t, f.officerToken, "GET", f.taskRoute("result"), nil, 200, "")["result"].(map[string]any)
		httpEvidence, ok := original["evidence"].([]any)
		require.True(t, ok)
		require.Len(t, httpEvidence, 1)
		sequence := httpEvidence[0].(map[string]any)["archiveSequence"]
		t.Logf("original HTTP evidence archiveSequence=%v", sequence)
		assert.Equal(t, json.Number(pgSequence), sequence, "wire evidence sequence must match the exact PostgreSQL value")
		var pgDuration string
		require.NoError(t, f.db.Raw("SELECT check_result->>'duration' FROM conflict_check_records WHERE check_id=?", f.task).Scan(&pgDuration).Error)
		ownerResult := f.request(t, f.ownerToken, "GET", f.taskRoute("result"), nil, 200, "")["result"].(map[string]any)
		assert.Equal(t, json.Number(pgDuration), ownerResult["duration"], "numeric fields visible to the lawyer must also remain exact")
		assert.NotContains(t, ownerResult, "evidence", "the owner view must keep its existing field boundary")
		decision, ok := original["decision"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "COMPLETE", decision["coverageStatus"])
		require.Equal(t, "REVIEW_REQUIRED", decision["status"])
		review := f.request(t, f.officerToken, "GET", f.taskRoute("review"), nil, 200, "")
		require.Equal(t, json.Number(fmt.Sprint(f.officer.ID)), review["reviewerId"])
		require.Equal(t, f.officer.Username, review["reviewerName"])
		var signed []models.ConflictReview
		require.NoError(t, f.db.Where("check_id=?", f.task).Find(&signed).Error)
		require.Len(t, signed, 1)
		require.Equal(t, f.officer.ID, signed[0].ReviewerID)
		require.Equal(t, f.officer.Username, signed[0].ReviewerName)
		require.Equal(t, waiverOpinionText, signed[0].Notes)
		require.Equal(t, "waiver_requested", signed[0].Decision)
		t.Logf("PG review audit id=%d username=%q role=%s", signed[0].ReviewerID, signed[0].ReviewerName, f.officer.Role)
		require.Equal(t, waiverOpinionText, review["notes"])
		require.Equal(t, "waiver_requested", review["decision"])
		frozenRows := func() string {
			t.Helper()
			var rows string
			require.NoError(t, f.db.Raw(`SELECT jsonb_build_array(to_jsonb(r), r.search_parameters::text, r.check_result::text, r.xmin::text,
			    (SELECT jsonb_agg(to_jsonb(v) ORDER BY id) FROM conflict_reviews v WHERE v.check_id=r.check_id))::text
			    FROM conflict_check_records r WHERE r.check_id=?`, f.task).Scan(&rows).Error)
			require.NotEmpty(t, rows)
			return fmt.Sprintf("%x", sha256.Sum256([]byte(rows)))
		}
		preWaiver := frozenRows()
		checkEvidence := func(stage string) {
			t.Helper()
			f.checkPrecision(t, stage)
			after := frozenRows()
			t.Logf("%s PG original rows SHA256 before=%s after=%s", stage, preWaiver, after)
			assert.Equal(t, preWaiver, after, "%s changed the original database evidence", stage)
			result := f.request(t, f.officerToken, "GET", f.taskRoute("result"), nil, 200, "")
			assert.Equal(t, original, result["result"], "%s changed the result, including its machine decision", stage)
			assert.Equal(t, review, f.request(t, f.officerToken, "GET", f.taskRoute("review"), nil, 200, ""), stage)
		}
		application := f.request(t, f.ownerToken, "POST", "/approvals/"+f.approval+"/waiver-request", f.createBody(), 200, "")
		require.NotEmpty(t, application["id"])
		id := application["id"].(string)
		require.Equal(t, "UNDER_REVIEW", application["status"])
		var saved models.WaiverApplication
		require.NoError(t, f.db.First(&saved, "id=?", id).Error)
		require.Equal(t, f.task, saved.ConflictCheckID)
		require.Equal(t, fmt.Sprint(f.userID), saved.CreatedBy)
		require.NotNil(t, saved.CaseID)
		require.Equal(t, f.caseID, *saved.CaseID)
		require.NotNil(t, saved.AssignedReviewer)
		require.Equal(t, fmt.Sprint(f.approver.ID), *saved.AssignedReviewer)
		require.Equal(t, "UNDER_REVIEW", saved.Status)
		checkEvidence("applied")
		path := "/waivers/" + id
		pending := f.snapshot(t)
		f.request(t, f.ownerToken, "POST", path+"/decision", approve, 403, "WAIVER_FORBIDDEN")
		require.Equal(t, pending, f.snapshot(t))
		accepted := f.request(t, f.approverToken, "POST", path+"/decision", approve, 200, "")
		require.Equal(t, "APPROVED", accepted["status"])
		checkEvidence("approved")
		var records []models.WaiverApprovalRecord
		require.NoError(t, f.db.Where("waiver_application_id=?", id).Find(&records).Error)
		require.Len(t, records, 1)
		record := records[0]
		assert.Equal(t, fmt.Sprint(f.approver.ID), record.ApproverID)
		assert.Equal(t, f.approver.Name, record.ApproverName)
		assert.Equal(t, f.approver.Role, record.ApproverRole)
		assert.Equal(t, "APPROVE", record.Decision)
		assert.Equal(t, approve["decision_reason"], record.DecisionReason)
		t.Logf("PG approval audit id=%s name=%q role=%s", record.ApproverID, record.ApproverName, record.ApproverRole)
		byTask := f.request(t, f.ownerToken, "GET", f.taskRoute("waiver"), nil, 200, "")
		require.Equal(t, id, byTask["id"])
		require.Equal(t, "APPROVED", byTask["status"])
		detail := f.request(t, f.ownerToken, "GET", path, nil, 200, "")
		require.Equal(t, id, detail["id"])
		require.Equal(t, "APPROVED", detail["status"])
		audits, ok := detail["approval_records"].([]any)
		require.True(t, ok)
		require.Len(t, audits, 1)
		audit := audits[0].(map[string]any)
		assert.Equal(t, record.ID, audit["id"])
		assert.Equal(t, fmt.Sprint(f.approver.ID), audit["approver_id"])
		assert.Equal(t, f.approver.Name, audit["approver_name"])
		assert.Equal(t, f.approver.Role, audit["approver_role"])
		assert.Equal(t, "APPROVE", audit["decision"])
		checkEvidence("reopened")
	})
}
