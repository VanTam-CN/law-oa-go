//go:build np_m1_pg

package m1_test

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"law-oa-go/internal/models"
)

// The waiver page posts without assigned_reviewer. The server must resolve the
// currently appointed compliance reviewer itself, let that reviewer approve,
// and leave the signed conflict evidence untouched. Each fixture creates its
// own accounts and rows, so this test never depends on state left by others.
func TestWaiverOmittedReviewerNativeApprovePG(t *testing.T) {
	db := isolatedDB(t)
	other := models.User{Username: "unassigned-" + uuid.NewString(), Name: "Synthetic unassigned reviewer", Email: uuid.NewString() + "@qa.invalid", Password: "disabled-synthetic", Role: "compliance", Status: "active"}
	require.NoError(t, db.Create(&other).Error)
	f := newWaiverHTTPFixture(t, "COMPLETE", "COMPLETE", "waiver_requested")
	frozen := func(stage string) string {
		t.Helper()
		var rows string
		require.NoError(t, f.db.Raw(`SELECT jsonb_build_array(
			r.xmin::text, r.search_parameters::text, r.check_result::text,
			(SELECT jsonb_agg(to_jsonb(v) ORDER BY id) FROM conflict_reviews v WHERE v.check_id=r.check_id))::text
			FROM conflict_check_records r WHERE r.check_id=?`, f.task).Scan(&rows).Error)
		require.NotEmpty(t, rows)
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(rows)))
		t.Logf("%s original evidence SHA256 %s", stage, digest)
		return digest
	}
	before := frozen("before-create")
	body := map[string]any{
		"rationale":           "Synthetic request submitted without an explicit reviewer",
		"proposed_conditions": []string{"Separate teams and document consent"},
		"duration_days":       180,
		"review_priority":     "MEDIUM",
	}
	app := f.request(t, f.ownerToken, "POST", f.taskRoute("waiver"), body, 200, "")
	require.Equal(t, "UNDER_REVIEW", app["status"])
	id := app["id"].(string)
	var saved models.WaiverApplication
	require.NoError(t, f.db.First(&saved, "id=?", id).Error)
	require.NotNil(t, saved.AssignedReviewer, "omitted request must still persist an assigned reviewer")
	require.Equal(t, fmt.Sprint(f.approver.ID), *saved.AssignedReviewer)
	require.Equal(t, f.task, saved.ConflictCheckID)
	require.Equal(t, fmt.Sprint(f.userID), saved.CreatedBy)
	require.NotNil(t, saved.CurrentStage)
	require.Equal(t, "COMPLIANCE_REVIEW", *saved.CurrentStage)
	require.Equal(t, before, frozen("after-create"))

	approve := map[string]string{"decision": "APPROVE", "decision_reason": "Synthetic independent determination"}
	accepted := f.request(t, f.approverToken, "POST", "/waivers/"+id+"/decision", approve, 200, "")
	require.Equal(t, "APPROVED", accepted["status"])
	require.Equal(t, before, frozen("after-approve"))

	var records []models.WaiverApprovalRecord
	require.NoError(t, f.db.Where("waiver_application_id=?", id).Find(&records).Error)
	require.Len(t, records, 1)
	require.Equal(t, fmt.Sprint(f.approver.ID), records[0].ApproverID)
	require.Equal(t, f.approver.Name, records[0].ApproverName)
	require.Equal(t, f.approver.Role, records[0].ApproverRole)
	require.Equal(t, "APPROVE", records[0].Decision)

	byTask := f.request(t, f.ownerToken, "GET", f.taskRoute("waiver"), nil, 200, "")
	require.Equal(t, id, byTask["id"])
	require.Equal(t, "APPROVED", byTask["status"])
	detail := f.request(t, f.ownerToken, "GET", "/waivers/"+id, nil, 200, "")
	require.Equal(t, "APPROVED", detail["status"])
	audits, ok := detail["approval_records"].([]any)
	require.True(t, ok)
	require.Len(t, audits, 1)
	require.Equal(t, before, frozen("reopened"))
}
