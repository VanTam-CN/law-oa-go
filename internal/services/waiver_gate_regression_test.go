package services

// Regression coverage for the waiver approval gate blocking items:
//   - G1: the five opinion read outcomes (absent row / standard adverse /
//     legitimate other value / present-but-uninterpretable / read failure);
//     "present but uninterpretable" pauses instead of continuing like an
//     absent opinion, and no alias is invented (H05/H06 shapes).
//   - G2: only a COMPLETED detection passes eligibility (P-RUN/P-FAIL shapes).
//   - G3: waiver dispatch and decisions reuse the review entry's same-source
//     independence validation — direct-management recusal plus appointment.
//
// Every fixture is synthetic in-memory SQLite. No business service, no real
// case data, no waiver execution.
import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"law-oa-go/internal/models"
	"law-oa-go/internal/repositories"
)

// gateReviewFake implements only the review lookup used by eligibility.
type gateReviewFake struct {
	WaiverWorkflowRepository // deliberately nil: eligibility touches nothing else
	lookup                   func(context.Context, string) (*models.ConflictReview, error)
	reads                    int
}

func (f *gateReviewFake) GetLatestConflictReview(ctx context.Context, checkID string) (*models.ConflictReview, error) {
	f.reads++
	return f.lookup(ctx, checkID)
}

type gateEligibilityCase struct {
	id       string
	row      *models.ConflictReview // nil = absent row
	rowErr   error
	embedded map[string]any // CheckResult["review"]; nil key absent
	status   string         // CheckStatus; default COMPLETED
	want     string         // "" = NEXT_CHECK (no gate error)
}

func (c gateEligibilityCase) record() *models.ConflictCheckRecord {
	status := c.status
	if status == "" {
		status = "COMPLETED"
	}
	result := models.JSON{"decision": map[string]any{"status": "REVIEW_REQUIRED", "coverageStatus": "COMPLETE"}}
	if c.embedded != nil {
		result["review"] = c.embedded
	}
	return &models.ConflictCheckRecord{
		CheckID: "GATE-" + c.id, CheckStatus: status,
		SearchParameters: models.JSON{"coverage_status": "COMPLETE"},
		CheckResult:      result, UserID: 7,
	}
}

func runGateEligibilityCase(t *testing.T, c gateEligibilityCase) error {
	t.Helper()
	fake := &gateReviewFake{lookup: func(context.Context, string) (*models.ConflictReview, error) {
		return c.row, c.rowErr
	}}
	service := NewWaiverWorkflowService(fake, nil, nil, nil)
	return service.checkWaiverEligibility(context.Background(), c.record())
}

func assertGateCode(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" {
		require.NoError(t, err)
		return
	}
	require.Error(t, err)
	var gate *ApprovalConflictGateError
	require.ErrorAs(t, err, &gate)
	assert.Equal(t, want, gate.Code)
}

// TestWaiverGateReviewClassification is the G1 regression: the five read
// outcomes over both opinion sources, including the H05/H06 shapes that used
// to continue like an absent opinion.
func TestWaiverGateReviewClassification(t *testing.T) {
	review := func(decision string) *models.ConflictReview {
		return &models.ConflictReview{CheckID: "GATE", Decision: decision}
	}
	cases := []gateEligibilityCase{
		// 确无行：两处都没有意见 → 本项继续。
		{id: "ROW-NONE", want: ""},
		// 标准不利（含规范化大小写与空白）→ 阻断。
		{id: "ROW-ADVERSE", row: review("insufficient_information"), want: "CONFLICT_REVIEW_INSUFFICIENT"},
		{id: "ROW-ADVERSE-NORM", row: review("  INSUFFICIENT_INFORMATION  "), want: "CONFLICT_REVIEW_INSUFFICIENT"},
		// 合法其他值 → 本项继续。
		{id: "ROW-NO-CONFLICT", row: review("no_conflict"), want: ""},
		{id: "ROW-CONFIRMED", row: review("confirmed_conflict"), want: ""},
		{id: "ROW-FALSE-POSITIVE", row: review("false_positive"), want: ""},
		{id: "ROW-WAIVER-REQUESTED", row: review("waiver_requested"), want: ""},
		// 存在但不可解释：空结论（H05）与未收录缩写（H06）暂停，不再 NEXT_CHECK。
		{id: "ROW-EMPTY-H05", row: review(""), want: "CONFLICT_REVIEW_UNINTERPRETABLE"},
		{id: "ROW-UNKNOWN-H06", row: review("insufficient_info"), want: "CONFLICT_REVIEW_UNINTERPRETABLE"},
		{id: "ROW-CHINESE", row: review("信息不足"), want: "CONFLICT_REVIEW_UNINTERPRETABLE"},
		// 读取失败：错误上抛，不得当作无意见放行。
		{id: "READ-ERROR", rowErr: errors.New("boom"), want: "READ_ERROR"},
		// 快照形状：标准码阻断，合法值继续，缺键/空值/中文标签/异键暂停。
		{id: "SNAP-ADVERSE", embedded: map[string]any{"decision": "insufficient_information"}, want: "CONFLICT_REVIEW_INSUFFICIENT"},
		{id: "SNAP-ADVERSE-NORM", embedded: map[string]any{"decision": " Insufficient_Information "}, want: "CONFLICT_REVIEW_INSUFFICIENT"},
		{id: "SNAP-LEGIT", embedded: map[string]any{"decision": "waiver_requested"}, want: ""},
		{id: "SNAP-NO-DECISION-H01", embedded: map[string]any{"reviewerName": "核查岗", "notes": "信息不足"}, want: "CONFLICT_REVIEW_UNINTERPRETABLE"},
		{id: "SNAP-NULL-H02", embedded: map[string]any{"decision": nil, "notes": "信息不足"}, want: "CONFLICT_REVIEW_UNINTERPRETABLE"},
		{id: "SNAP-CHINESE-H03", embedded: map[string]any{"decision": "信息不足"}, want: "CONFLICT_REVIEW_UNINTERPRETABLE"},
		{id: "SNAP-STATUS-KEY-H04", embedded: map[string]any{"status": "insufficient_information"}, want: "CONFLICT_REVIEW_UNINTERPRETABLE"},
		// 双来源优先级：不利信号不可被另一来源覆盖；不可解释在无不利时暂停。
		{id: "MIX-ADVERSE-TABLE-LEGIT-SNAP", row: review("insufficient_information"), embedded: map[string]any{"decision": "false_positive"}, want: "CONFLICT_REVIEW_INSUFFICIENT"},
		{id: "MIX-LEGIT-TABLE-ADVERSE-SNAP", row: review("waiver_requested"), embedded: map[string]any{"decision": "insufficient_information"}, want: "CONFLICT_REVIEW_INSUFFICIENT"},
		{id: "MIX-LEGIT-TABLE-HOLD-SNAP", row: review("no_conflict"), embedded: map[string]any{"decision": ""}, want: "CONFLICT_REVIEW_UNINTERPRETABLE"},
		{id: "MIX-HOLD-TABLE-ADVERSE-SNAP", row: review("unknown_value"), embedded: map[string]any{"decision": "insufficient_information"}, want: "CONFLICT_REVIEW_INSUFFICIENT"},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			err := runGateEligibilityCase(t, c)
			if c.want == "READ_ERROR" {
				require.Error(t, err)
				var gate *ApprovalConflictGateError
				assert.False(t, errors.As(err, &gate), "read failure must not become a gate code")
				assert.ErrorContains(t, err, "boom")
				return
			}
			assertGateCode(t, err, c.want)
		})
	}
}

// TestWaiverGateCompletionStatus is the G2 regression (P-RUN/P-FAIL and
// friends): a nonterminal detection status must block before any opinion read.
func TestWaiverGateCompletionStatus(t *testing.T) {
	for _, status := range []string{"COMPLETED", "RUNNING", "FAILED", "PROCESSING", "QUEUED", ""} {
		t.Run("P-"+statusOrDefault(status), func(t *testing.T) {
			fake := &gateReviewFake{lookup: func(context.Context, string) (*models.ConflictReview, error) {
				return nil, nil
			}}
			service := NewWaiverWorkflowService(fake, nil, nil, nil)
			record := gateEligibilityCase{id: "STATE"}.record()
			record.CheckStatus = status
			err := service.checkWaiverEligibility(context.Background(), record)
			if status == "COMPLETED" {
				assertGateCode(t, err, "")
				assert.Equal(t, 1, fake.reads, "completed check proceeds to the opinion read")
				return
			}
			assertGateCode(t, err, "CONFLICT_CHECK_NOT_COMPLETED")
			assert.Equal(t, 0, fake.reads, "nonterminal status must not read opinions")
		})
	}
}

func statusOrDefault(status string) string {
	if status == "" {
		return "EMPTY"
	}
	return status
}

// gateIndependenceFixture seeds a synthetic formal case with the gate tables,
// mirror record and configurable user relations on a fresh SQLite database.
type gateIndependenceFixture struct {
	db       *gorm.DB
	service  *WaiverWorkflowService
	checkID  string
	record   *models.ConflictCheckRecord
	caseRow  *models.Case
	ownerID  uint // manager of the owner (conflicted reviewer), 0 = none
	reviewer uint // independent registered reviewer
}

func newGateIndependenceFixture(t *testing.T, ownerManagerID uint) *gateIndependenceFixture {
	t.Helper()
	db := setupSQLiteForConflictDetection(t)
	require.NoError(t, db.AutoMigrate(
		&models.ConflictCheckRecord{}, &models.ConflictReview{},
		&models.WaiverApplication{}, &models.WaiverApprovalRecord{},
		&models.WaiverSignature{}, &models.WaiverMonitoringRecord{},
		&models.ConflictReviewerAssignment{}, &models.ComplianceAuditEvent{}, &models.ApprovalRequest{},
	))
	newUser := func(id uint, role string, managerID *uint) {
		t.Helper()
		user := models.User{ID: id, Role: role, Status: "active", ManagerID: managerID}
		user.Username = fmt.Sprintf("gate-user-%d", id)
		user.Email = user.Username + "@example.test"
		require.NoError(t, db.Create(&user).Error)
	}
	newUser(7, "lawyer", nil)
	if ownerManagerID > 0 {
		require.NoError(t, db.Model(&models.User{}).Where("id = 7").Update("manager_id", ownerManagerID).Error)
	}
	newUser(9, "conflict_officer", nil)
	newUser(11, "compliance", nil) // becomes manager-of-owner when ownerManagerID set
	newUser(12, "compliance", nil)
	newUser(13, "compliance", nil) // authorized dispatch actor, never a candidate
	f := &gateIndependenceFixture{
		db: db, checkID: "gate-independence-check",
		record: &models.ConflictCheckRecord{
			CheckID: "gate-independence-check", ClientID: "1", UserID: 7, HasConflict: true, CheckStatus: "COMPLETED",
			SearchParameters: models.JSON{"coverage_status": "COMPLETE", "subjectCaseId": "910001"},
			CheckResult:      models.JSON{"decision": map[string]any{"status": "REVIEW_REQUIRED", "coverageStatus": "COMPLETE"}},
		},
		ownerID: ownerManagerID, reviewer: 9,
	}
	require.NoError(t, repositories.NewConflictRepository(db, nil).SaveCheckRecord(context.Background(), f.record))
	f.caseRow = &models.Case{
		ID: 910001, CaseNumber: "GATE-910001", Title: "豁免独立性合成案件",
		ClientID: 1, LawyerID: 7, CaseType: "civil", Status: "active",
		CreatedBy: "7", ConflictCheckID: f.checkID,
	}
	require.NoError(t, db.Create(f.caseRow).Error)
	f.service = NewWaiverWorkflowService(
		repositories.NewEnhancedConflictRepository(db),
		repositories.NewConflictRepository(db, nil),
		nil, repositories.NewUserRepository(db),
	).WithIndependenceGate(db)
	return f
}

func (f *gateIndependenceFixture) appoint(t *testing.T, reviewer uint) {
	t.Helper()
	_, err := AssignConflictReviewer(context.Background(), f.db, AuthActor{UserID: 9, Role: "conflict_officer"}, f.checkID, ConflictReviewerAssignmentInput{
		ReviewerID: reviewer, RecusalDeclared: true, IndependenceReason: "登记核查岗任命（夹具）",
	})
	require.NoError(t, err)
}

func (f *gateIndependenceFixture) application(t *testing.T) *models.WaiverApplication {
	t.Helper()
	applications, err := f.service.waiverRepo.GetWaiverApplicationsByConflictCheck(context.Background(), f.checkID)
	require.NoError(t, err)
	require.Len(t, applications, 1)
	return applications[0]
}

func reviewerErrorCode(t *testing.T, err error) string {
	t.Helper()
	require.Error(t, err)
	var reviewer *ConflictReviewerError
	require.ErrorAs(t, err, &reviewer)
	return reviewer.Code
}

// TestWaiverGateDispatchIndependence is the G3 dispatch regression: the
// applying lawyer cannot appoint or bypass the appointment; the appointment
// must match; direct-management recusal is enforced on explicit and
// auto-resolved candidates; authorized actors appoint through the auditable
// source.
func TestWaiverGateDispatchIndependence(t *testing.T) {
	t.Run("lawyer without appointment fails closed", func(t *testing.T) {
		f := newGateIndependenceFixture(t, 0)
		_, err := f.service.CreateWaiver(context.Background(), "", "7", "申请律师", "lawyer", &CreateWaiverRequest{
			ConflictCheckID: f.checkID, Rationale: "未任命不得分派", AssignedReviewer: "9", ProposedConditions: []string{"隔离"},
		})
		assert.Equal(t, "REVIEWER_ASSIGNMENT_REQUIRED", reviewerErrorCode(t, err))
	})

	t.Run("lawyer proceeds on existing appointment and audit trail exists", func(t *testing.T) {
		f := newGateIndependenceFixture(t, 0)
		f.appoint(t, 9)
		application, err := f.service.CreateWaiver(context.Background(), "", "7", "申请律师", "lawyer", &CreateWaiverRequest{
			ConflictCheckID: f.checkID, Rationale: "已有同源任命", AssignedReviewer: "9", ProposedConditions: []string{"隔离"},
		})
		require.NoError(t, err)
		assert.Equal(t, "9", valueOrEmpty(application.AssignedReviewer))
		var assignment models.ConflictReviewerAssignment
		require.NoError(t, f.db.Where("check_id = ?", f.checkID).Order("created_at DESC").First(&assignment).Error)
		assert.Equal(t, uint(9), assignment.ReviewerID)
		assert.True(t, assignment.RecusalDeclared)
		var audits int64
		require.NoError(t, f.db.Model(&models.ComplianceAuditEvent{}).
			Where("event_type = ?", "CONFLICT_REVIEWER_ASSIGNED").Count(&audits).Error)
		assert.Equal(t, int64(1), audits, "appointment must be audited through the review source")
	})

	t.Run("authorized business-management actor appoints through the same source", func(t *testing.T) {
		f := newGateIndependenceFixture(t, 0)
		application, err := f.service.CreateWaiver(context.Background(), "", "13", "合规负责人", "compliance", &CreateWaiverRequest{
			ConflictCheckID: f.checkID, Rationale: "授权岗分派", AssignedReviewer: "12", ProposedConditions: []string{"隔离"},
		})
		require.NoError(t, err)
		assert.Equal(t, "12", valueOrEmpty(application.AssignedReviewer))
		var assignment models.ConflictReviewerAssignment
		require.NoError(t, f.db.Where("check_id = ? AND reviewer_id = ?", f.checkID, 12).First(&assignment).Error)
		assert.Equal(t, uint(13), assignment.AssignedBy)
	})

	t.Run("management actor without appointment keeps role-based dispatch", func(t *testing.T) {
		f := newGateIndependenceFixture(t, 0)
		application, err := f.service.CreateWaiver(context.Background(), "", "13", "合规负责人", "compliance", &CreateWaiverRequest{
			ConflictCheckID: f.checkID, Rationale: "无任命时按角色选人", ProposedConditions: []string{"隔离"},
		})
		require.NoError(t, err)
		assert.Equal(t, "11", valueOrEmpty(application.AssignedReviewer), "unappointed omission must keep the original role-based candidate order")
		var assignment models.ConflictReviewerAssignment
		require.NoError(t, f.db.Where("check_id = ? AND reviewer_id = ?", f.checkID, 11).First(&assignment).Error)
		assert.Equal(t, uint(13), assignment.AssignedBy)
	})

	t.Run("manager of the owner is recused on explicit dispatch", func(t *testing.T) {
		f := newGateIndependenceFixture(t, 11) // user 11 manages the owner (7)
		_, err := f.service.CreateWaiver(context.Background(), "", "13", "合规负责人", "compliance", &CreateWaiverRequest{
			ConflictCheckID: f.checkID, Rationale: "管理层关系回避", AssignedReviewer: "11", ProposedConditions: []string{"隔离"},
		})
		assert.Equal(t, "REVIEWER_CONFLICTED", reviewerErrorCode(t, err))
	})

	t.Run("auto-resolution skips the manager-of-owner candidate", func(t *testing.T) {
		f := newGateIndependenceFixture(t, 11)
		// The lawyer can only proceed with the candidate the review chain
		// already appointed; candidate 11 is skipped by the recusal filter.
		f.appoint(t, 12)
		application, err := f.service.CreateWaiver(context.Background(), "", "7", "申请律师", "lawyer", &CreateWaiverRequest{
			ConflictCheckID: f.checkID, Rationale: "自动分派须回避管理层关系", ProposedConditions: []string{"隔离"},
		})
		require.NoError(t, err)
		assert.Equal(t, "12", valueOrEmpty(application.AssignedReviewer), "conflicted candidate 11 must be skipped")
	})

	t.Run("dispatch without the gate database fails closed", func(t *testing.T) {
		// With mock repositories the lock helper passes a nil transaction, so
		// a service constructed without WithIndependenceGate keeps a nil gate
		// handle and must fail closed instead of skipping the gate.
		f := newGateIndependenceFixture(t, 0)
		checks := newAsyncConflictRepoMock()
		require.NoError(t, checks.SaveCheckRecord(context.Background(), f.record))
		ungated := NewWaiverWorkflowService(newWaiverWorkflowRepoMock(), checks, nil, repositories.NewUserRepository(f.db))
		_, err := ungated.CreateWaiver(context.Background(), "", "7", "申请律师", "lawyer", &CreateWaiverRequest{
			ConflictCheckID: f.checkID, Rationale: "无门禁库句柄", AssignedReviewer: "9", ProposedConditions: []string{"隔离"},
		})
		assert.Equal(t, "REVIEWER_GATE_UNAVAILABLE", reviewerErrorCode(t, err))
	})
}

// TestWaiverGateDecisionIndependence is the G3 decision regression: decisions
// require the appointed independent reviewer; other management roles are
// rejected by the same-source appointment validation.
func TestWaiverGateDecisionIndependence(t *testing.T) {
	build := func(t *testing.T) (*gateIndependenceFixture, *models.WaiverApplication) {
		f := newGateIndependenceFixture(t, 0)
		f.appoint(t, 9)
		application, err := f.service.CreateWaiver(context.Background(), "", "7", "申请律师", "lawyer", &CreateWaiverRequest{
			ConflictCheckID: f.checkID, Rationale: "决定门回归", AssignedReviewer: "9", ProposedConditions: []string{"隔离"},
		})
		require.NoError(t, err)
		return f, application
	}
	decide := func(f *gateIndependenceFixture, id, actor, role, decision string) error {
		_, err := f.service.DecideWaiver(context.Background(), id, actor, "复核人", role, &WaiverDecisionRequest{
			Decision: decision, DecisionReason: "合成决定",
		})
		return err
	}

	t.Run("appointed reviewer approves", func(t *testing.T) {
		f, application := build(t)
		decided, err := f.service.DecideWaiver(context.Background(), application.ID, "9", "核查人", "conflict_officer", &WaiverDecisionRequest{
			Decision: "APPROVE", DecisionReason: "条件完整",
		})
		require.NoError(t, err)
		assert.Equal(t, WaiverStatusApproved, decided.Status)
	})

	t.Run("management role outside the appointment is rejected", func(t *testing.T) {
		f, application := build(t)
		err := decide(f, application.ID, "12", "compliance", "APPROVE")
		assert.Equal(t, "REVIEWER_ASSIGNMENT_MISMATCH", reviewerErrorCode(t, err))
		// 失败决定不产生任何审批记录或状态变化。
		stored := f.application(t)
		assert.Equal(t, WaiverStatusUnderReview, stored.Status)
		records, err := f.service.waiverRepo.GetWaiverApprovalRecords(context.Background(), application.ID)
		require.NoError(t, err)
		assert.Empty(t, records)
	})

	t.Run("decision without the gate database fails closed", func(t *testing.T) {
		f, application := build(t)
		checks := newAsyncConflictRepoMock()
		require.NoError(t, checks.SaveCheckRecord(context.Background(), f.record))
		mockWaivers := newWaiverWorkflowRepoMock()
		mockWaivers.applications[application.ID] = application
		ungated := NewWaiverWorkflowService(mockWaivers, checks, nil, repositories.NewUserRepository(f.db))
		_, err := ungated.DecideWaiver(context.Background(), application.ID, "9", "核查人", "conflict_officer", &WaiverDecisionRequest{
			Decision: "APPROVE", DecisionReason: "无门禁库句柄",
		})
		assert.Equal(t, "REVIEWER_GATE_UNAVAILABLE", reviewerErrorCode(t, err))
	})
}
