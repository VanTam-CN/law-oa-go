package services

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"law-oa-go/internal/models"
	"law-oa-go/internal/repositories"
)

const (
	WaiverStatusUnderReview = "UNDER_REVIEW"
	WaiverStatusApproved    = "APPROVED"
	WaiverStatusRejected    = "REJECTED"
	WaiverStatusExpired     = "EXPIRED"
	// A waiver may have no fixed expiry date, but it must still be reviewed
	// periodically. Once that review is overdue it is no longer a usable
	// exception and every controlled action must fail closed.
	WaiverStatusReviewOverdue = "WAIVER_REVIEW_OVERDUE"

	WaiverDecisionApprove        = "APPROVE"
	WaiverDecisionReject         = "REJECT"
	WaiverDecisionRequestChanges = "REQUEST_CHANGES"
	WaiverDecisionEscalate       = "ESCALATE"
)

var (
	ErrWaiverNotFound  = errors.New("waiver application not found")
	ErrWaiverForbidden = errors.New("waiver operation forbidden")
)

type WaiverWorkflowRepository interface {
	WithLockedWaiverCheck(ctx context.Context, checkID string, fn func(*gorm.DB) error) error
	GetLatestConflictReview(ctx context.Context, checkID string) (*models.ConflictReview, error)
	CreateWaiverApplication(ctx context.Context, application *models.WaiverApplication) error
	GetWaiverApplication(ctx context.Context, id string) (*models.WaiverApplication, error)
	GetWaiverApplicationsByConflictCheck(ctx context.Context, conflictCheckID string) ([]*models.WaiverApplication, error)
	UpdateWaiverApplication(ctx context.Context, application *models.WaiverApplication) error
	CreateWaiverApprovalRecord(ctx context.Context, record *models.WaiverApprovalRecord) error
	GetWaiverApprovalRecords(ctx context.Context, applicationID string) ([]*models.WaiverApprovalRecord, error)
}

type WaiverWorkflowService struct {
	waiverRepo   WaiverWorkflowRepository
	conflictRepo repositories.BasicConflictRepository
	inboxRepo    repositories.InboxRepository
	userRepo     repositories.UserRepository
	// db backs the same-source independence gate (conflict_reviewer_service.go).
	// It is bound to the locked transaction inside withLockedCheck. A nil db
	// makes the waiver dispatch/decision gates fail closed.
	db *gorm.DB
}

func NewWaiverWorkflowService(
	waiverRepo WaiverWorkflowRepository,
	conflictRepo repositories.BasicConflictRepository,
	inboxRepo repositories.InboxRepository,
	userRepo repositories.UserRepository,
) *WaiverWorkflowService {
	return &WaiverWorkflowService{
		waiverRepo:   waiverRepo,
		conflictRepo: conflictRepo,
		inboxRepo:    inboxRepo,
		userRepo:     userRepo,
	}
}

// WithIndependenceGate attaches the database handle used by the same-source
// independence validation shared with the review entry. Without it, waiver
// dispatch and decisions fail closed instead of bypassing the gate.
func (s *WaiverWorkflowService) WithIndependenceGate(db *gorm.DB) *WaiverWorkflowService {
	s.db = db
	return s
}

type CreateWaiverRequest struct {
	ConflictCheckID             string                   `json:"conflict_check_id"`
	CaseID                      string                   `json:"case_id"`
	ClientID                    string                   `json:"client_id"`
	LawyerID                    string                   `json:"lawyer_id"`
	WaiverType                  string                   `json:"waiver_type"`
	WaiverCategory              string                   `json:"waiver_category"`
	ConflictSummary             string                   `json:"conflict_summary"`
	Conflicts                   []map[string]interface{} `json:"conflicts"`
	RiskAssessment              map[string]interface{}   `json:"risk_assessment"`
	ProposedConditions          []string                 `json:"proposed_conditions"`
	Limitations                 []string                 `json:"limitations"`
	MonitoringRequirements      []string                 `json:"monitoring_requirements"`
	ReportingRequirements       []string                 `json:"reporting_requirements"`
	Rationale                   string                   `json:"rationale" binding:"required"`
	SupportingEvidence          []map[string]interface{} `json:"supporting_evidence"`
	AlternativesConsidered      []string                 `json:"alternatives_considered"`
	ClientRepresentativeName    string                   `json:"client_representative_name"`
	ClientRepresentativeTitle   string                   `json:"client_representative_title"`
	ClientRepresentativeContact string                   `json:"client_representative_contact"`
	RequestingLawyerName        string                   `json:"requesting_lawyer_name"`
	RequestingLawyerTitle       string                   `json:"requesting_lawyer_title"`
	SupervisingLawyerName       string                   `json:"supervising_lawyer_name"`
	AssignedReviewer            string                   `json:"assigned_reviewer"`
	ReviewPriority              string                   `json:"review_priority"`
	DurationDays                *int                     `json:"duration_days"`
}

type WaiverDecisionRequest struct {
	AuthorizedCaseID       string                   `json:"-"`
	Decision               string                   `json:"decision" binding:"required"`
	DecisionReason         string                   `json:"decision_reason" binding:"required"`
	DecisionComments       string                   `json:"decision_comments"`
	ApproverName           string                   `json:"approver_name"`
	ApproverTitle          string                   `json:"approver_title"`
	ApproverRole           string                   `json:"approver_role"`
	ApprovedConditions     map[string]interface{}   `json:"approved_conditions"`
	ImposedLimitations     map[string]interface{}   `json:"imposed_limitations"`
	MonitoringRequirements map[string]interface{}   `json:"monitoring_requirements"`
	ReportingRequirements  map[string]interface{}   `json:"reporting_requirements"`
	RiskMitigationPlan     map[string]interface{}   `json:"risk_mitigation_plan"`
	FollowUpActions        []map[string]interface{} `json:"follow_up_actions"`
}

func (s *WaiverWorkflowService) withLockedCheck(ctx context.Context, checkID string, run func(*WaiverWorkflowService) (*models.WaiverApplication, error)) (*models.WaiverApplication, error) {
	var result *models.WaiverApplication
	err := s.waiverRepo.WithLockedWaiverCheck(ctx, checkID, func(tx *gorm.DB) error {
		bound := *s
		if tx != nil {
			bound.waiverRepo = repositories.NewEnhancedConflictRepository(tx)
			bound.conflictRepo = repositories.NewConflictRepository(tx, nil)
			bound.db = tx
			if s.inboxRepo != nil {
				bound.inboxRepo = repositories.NewInboxRepository(tx)
			}
			if s.userRepo != nil {
				bound.userRepo = repositories.NewUserRepository(tx)
			}
		}
		var err error
		result, err = run(&bound)
		return err
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrConflictTaskNotFound
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Legacy checks may store coverage in search_parameters and the review in check_result.
// An explicit adverse signal cannot be overridden by another representation.
func (s *WaiverWorkflowService) checkWaiverEligibility(ctx context.Context, record *models.ConflictCheckRecord) error {
	if conflictRecordHasNonWaivableDirectConflict(record) {
		return fmt.Errorf("%w: a confirmed direct conflict cannot be waived", ErrWaiverForbidden)
	}
	// G2: an in-flight or failed detection has no decidable evidence set.
	// QUEUED/RUNNING/PROCESSING/FAILED/empty must never pass; only the
	// terminal COMPLETED status of conflict_check_records may continue.
	if strings.ToUpper(strings.TrimSpace(record.CheckStatus)) != "COMPLETED" {
		return &ApprovalConflictGateError{"CONFLICT_CHECK_NOT_COMPLETED", "冲突检测尚未完成，不能处理豁免"}
	}
	decision := waiverObject(record.CheckResult["decision"])
	complete := false
	for _, fields := range []map[string]any{decision, record.CheckResult, record.SearchParameters} {
		for _, key := range []string{"coverageStatus", "coverage_status"} {
			if value, ok := fields[key]; ok {
				if !strings.EqualFold(strings.TrimSpace(fmt.Sprint(value)), ConflictCoverageComplete) {
					return &ApprovalConflictGateError{"CONFLICT_COVERAGE_INCOMPLETE", "冲突检测覆盖不足或未知，不能处理豁免"}
				}
				complete = true
			}
		}
	}
	if !complete {
		return &ApprovalConflictGateError{"CONFLICT_COVERAGE_INCOMPLETE", "缺少可验证的完整覆盖记录，不能处理豁免"}
	}
	review, err := s.waiverRepo.GetLatestConflictReview(ctx, record.CheckID)
	if err != nil {
		// G1: a failed opinion read is not an empty result. The error is
		// returned as-is so every entry point rejects instead of treating the
		// outage as "no opinion".
		return err
	}
	adverse, uninterpretable := classifyWaiverReviewEvidence(record, review)
	if adverse {
		return &ApprovalConflictGateError{"CONFLICT_REVIEW_INSUFFICIENT", "独立复核意见为资料不足，不能处理豁免"}
	}
	if uninterpretable {
		// G1: "present but uninterpretable" pauses. It must not be judged the
		// same as an absent opinion, and no alias is inferred from display
		// texts without a documented historical writer plus business
		// confirmation.
		return &ApprovalConflictGateError{"CONFLICT_REVIEW_UNINTERPRETABLE", "已有复核意见但结论为空或不可解释，已暂停豁免处理；请先人工核对意见原意"}
	}
	return nil
}

// Review decision vocabulary of migration 000051 (chk_conflict_review_decision).
const (
	waiverReviewClassificationAdverse         = "ADVERSE"
	waiverReviewClassificationLegitimate      = "LEGITIMATE"
	waiverReviewClassificationUninterpretable = "UNINTERPRETABLE"

	waiverReviewStandardInsufficient = "insufficient_information"
)

var waiverReviewStandardDecisions = map[string]struct{}{
	"no_conflict":              {},
	"confirmed_conflict":       {},
	"false_positive":           {},
	"insufficient_information": {},
	"waiver_requested":         {},
}

// classifyWaiverReviewDecision maps one raw decision value to one of the five
// read outcomes. Empty and unrecognized values are "present but
// uninterpretable"; only the exact standard codes (after trim and case-fold)
// are recognized, and insufficient_information is the sole adverse value.
func classifyWaiverReviewDecision(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	if normalized == "" {
		return waiverReviewClassificationUninterpretable
	}
	if _, ok := waiverReviewStandardDecisions[normalized]; !ok {
		return waiverReviewClassificationUninterpretable
	}
	if normalized == waiverReviewStandardInsufficient {
		return waiverReviewClassificationAdverse
	}
	return waiverReviewClassificationLegitimate
}

// classifyWaiverReviewEvidence evaluates both opinion sources: the latest
// independent-table row and the frozen check-result review object. An absent
// row and an absent review object carry no signal; a present review object
// without a readable decision (missing key, null, non-string, unknown code) is
// "present but uninterpretable". A failed read never reaches this helper.
func classifyWaiverReviewEvidence(record *models.ConflictCheckRecord, review *models.ConflictReview) (adverse, uninterpretable bool) {
	if review != nil {
		switch classifyWaiverReviewDecision(review.Decision) {
		case waiverReviewClassificationAdverse:
			adverse = true
		case waiverReviewClassificationUninterpretable:
			uninterpretable = true
		}
	}
	raw, ok := record.CheckResult["review"]
	if !ok || raw == nil {
		return adverse, uninterpretable
	}
	object := waiverObject(raw)
	if object == nil {
		// A review trace exists but is not a readable object shape.
		return adverse, true
	}
	switch classifyWaiverReviewDecision(firstReviewObjectString(object, "decision")) {
	case waiverReviewClassificationAdverse:
		adverse = true
	case waiverReviewClassificationUninterpretable:
		uninterpretable = true
	}
	return adverse, uninterpretable
}

func firstReviewObjectString(values map[string]any, key string) string {
	if value, ok := values[key]; ok && value != nil {
		if text, ok := value.(string); ok {
			return text
		}
	}
	return ""
}

func waiverObject(raw any) map[string]any {
	switch v := raw.(type) {
	case models.JSON:
		return v
	case map[string]any:
		return v
	}
	return nil
}

func (s *WaiverWorkflowService) CreateWaiver(ctx context.Context, approvalID, actorID, actorName, actorRole string, req *CreateWaiverRequest) (*models.WaiverApplication, error) {
	if strings.TrimSpace(req.ConflictCheckID) == "" {
		return nil, errors.New("conflict_check_id is required")
	}
	return s.withLockedCheck(ctx, req.ConflictCheckID, func(bound *WaiverWorkflowService) (*models.WaiverApplication, error) {
		return bound.createWaiver(ctx, approvalID, actorID, actorName, actorRole, req)
	})
}

func (s *WaiverWorkflowService) createWaiver(ctx context.Context, approvalID, actorID, actorName, actorRole string, req *CreateWaiverRequest) (*models.WaiverApplication, error) {
	if strings.TrimSpace(req.Rationale) == "" {
		return nil, errors.New("rationale is required")
	}
	if len(req.ProposedConditions) == 0 {
		return nil, errors.New("at least one risk-control condition is required")
	}
	conflictRecord, err := s.conflictRepo.GetCheckRecord(ctx, req.ConflictCheckID)
	if err != nil || conflictRecord == nil {
		return nil, ErrConflictTaskNotFound
	}
	if strings.TrimSpace(conflictRecord.ClientID) == "" || conflictRecord.UserID == 0 {
		return nil, fmt.Errorf("%w: 冲突检测记录缺少客户或承办律师绑定", ErrWaiverForbidden)
	}
	if strings.TrimSpace(req.ClientID) != "" && strings.TrimSpace(req.ClientID) != strings.TrimSpace(conflictRecord.ClientID) {
		return nil, fmt.Errorf("%w: 豁免申请客户与冲突检测记录不一致", ErrWaiverForbidden)
	}
	if strings.TrimSpace(req.LawyerID) != "" && strings.TrimSpace(req.LawyerID) != conflictRecordUserID(conflictRecord) {
		return nil, fmt.Errorf("%w: 豁免申请承办律师与冲突检测记录不一致", ErrWaiverForbidden)
	}
	if recordedCaseID := subjectCaseIDFromSearchParameters(conflictRecord.SearchParameters); recordedCaseID > 0 && strings.TrimSpace(req.CaseID) != "" && strings.TrimSpace(req.CaseID) != strconv.FormatUint(uint64(recordedCaseID), 10) {
		return nil, fmt.Errorf("%w: 豁免申请案件与冲突检测记录不一致", ErrWaiverForbidden)
	}
	if strconv.FormatUint(uint64(conflictRecord.UserID), 10) != actorID && !isConflictManagementRole(actorRole) {
		return nil, fmt.Errorf("%w: only the conflict task owner or a management reviewer may request a waiver", ErrWaiverForbidden)
	}
	if err := s.checkWaiverEligibility(ctx, conflictRecord); err != nil {
		return nil, err
	}
	if err := enforceWaiverCaseCoverage(ctx, s.db, req.CaseID, conflictRecord.CheckID); err != nil {
		return nil, err
	}
	decisionStatus := conflictRecordDecisionStatus(conflictRecord)
	if !conflictRecord.HasConflict && decisionStatus != "BLOCKED" && decisionStatus != "REVIEW_REQUIRED" {
		return nil, errors.New("waiver is only available for a blocked or review-required conflict check")
	}
	existing, err := s.waiverRepo.GetWaiverApplicationsByConflictCheck(ctx, req.ConflictCheckID)
	if err != nil {
		return nil, err
	}
	for _, application := range existing {
		if application != nil && application.Status != WaiverStatusRejected {
			return s.effectiveWaiver(ctx, application)
		}
	}
	ownerID := conflictRecordUserID(conflictRecord)
	reviewer, reviewerID, err := s.resolveAssignedWaiverReviewer(ctx, req.ConflictCheckID, conflictRecord, req.AssignedReviewer, actorID, ownerID)
	if err != nil {
		return nil, err
	}
	reviewerID = strconv.FormatUint(uint64(reviewer.ID), 10)
	if reviewerID == actorID || reviewerID == ownerID {
		return nil, fmt.Errorf("%w: an independent waiver reviewer is required", ErrWaiverForbidden)
	}
	// G3: waiver dispatch reuses the review entry's appointment source, so a
	// waiver chain cannot bypass the direct-management recusal and appointment
	// validation that every independent review conclusion passes.
	if err := s.ensureWaiverReviewerAppointment(ctx, req.ConflictCheckID, conflictRecord, reviewer, actorID, actorRole); err != nil {
		return nil, err
	}
	clientID := firstNonEmpty(req.ClientID, conflictRecordValue(conflictRecord, "client_id"))
	lawyerID := firstNonEmpty(req.LawyerID, conflictRecordUserID(conflictRecord), actorID)
	caseID := req.CaseID
	waiverType := strings.ToUpper(firstNonEmpty(req.WaiverType, "INFORMED_CONSENT"))
	waiverCategory := strings.ToUpper(firstNonEmpty(req.WaiverCategory, "CLIENT_CONSENT"))
	reviewPriority := strings.ToUpper(firstNonEmpty(req.ReviewPriority, "MEDIUM"))
	if !allowedWaiverValue(waiverType, "INFORMED_CONSENT", "ETHICAL_BARRIER", "INFORMATION_SCREEN", "STRUCTURAL_BARRIER") {
		return nil, errors.New("unsupported waiver_type")
	}
	if !allowedWaiverValue(waiverCategory, "CLIENT_CONSENT", "BARRIER_IMPLEMENTATION", "MONITORING_ARRANGEMENT", "SPECIAL_CIRCUMSTANCES") {
		return nil, errors.New("unsupported waiver_category")
	}
	if !allowedWaiverValue(reviewPriority, "LOW", "MEDIUM", "HIGH", "URGENT") {
		return nil, errors.New("unsupported review_priority")
	}
	if req.DurationDays != nil && (*req.DurationDays < 1 || *req.DurationDays > 3650) {
		return nil, errors.New("duration_days must be between 1 and 3650")
	}
	now := time.Now()
	stage := "COMPLIANCE_REVIEW"

	application := &models.WaiverApplication{
		BaseModel: models.BaseModel{
			ID: uuid.NewString(),
		},
		ApplicationNumber:        fmt.Sprintf("WV-%s-%06d", now.Format("20060102"), now.UnixNano()%1000000),
		ConflictCheckID:          req.ConflictCheckID,
		ClientID:                 clientID,
		LawyerID:                 lawyerID,
		WaiverType:               waiverType,
		WaiverCategory:           waiverCategory,
		ConflictSummary:          buildConflictSummary(req, conflictRecord),
		Conflicts:                toModelJSON(req.Conflicts),
		RiskAssessment:           buildWaiverRiskAssessment(req, conflictRecord),
		ProposedConditions:       toModelJSON(req.ProposedConditions),
		Limitations:              toModelJSON(req.Limitations),
		MonitoringRequirements:   toModelJSON(req.MonitoringRequirements),
		ReportingRequirements:    toModelJSON(req.ReportingRequirements),
		RequestedEffectiveDate:   now,
		DurationDays:             req.DurationDays,
		Rationale:                req.Rationale,
		SupportingEvidence:       toModelJSON(req.SupportingEvidence),
		AlternativesConsidered:   toModelJSON(req.AlternativesConsidered),
		ClientRepresentativeName: firstNonEmpty(req.ClientRepresentativeName, "待补充"),
		RequestingLawyerName:     firstNonEmpty(req.RequestingLawyerName, actorName, "待补充"),
		Status:                   WaiverStatusUnderReview,
		SubmissionDate:           &now,
		ReviewPriority:           reviewPriority,
		CurrentStage:             &stage,
		AssignedReviewer:         &reviewerID,
		ReviewDeadline:           waiverTimePtr(now.Add(48 * time.Hour)),
		CreatedBy:                actorID,
		UpdatedBy:                &actorID,
	}

	if caseID != "" {
		application.CaseID = &caseID
	}
	if req.DurationDays != nil && *req.DurationDays > 0 {
		expiresAt := now.Add(time.Duration(*req.DurationDays) * 24 * time.Hour)
		application.RequestedExpiryDate = &expiresAt
	}
	if req.ClientRepresentativeTitle != "" {
		application.ClientRepresentativeTitle = &req.ClientRepresentativeTitle
	}
	if req.ClientRepresentativeContact != "" {
		application.ClientRepresentativeContact = &req.ClientRepresentativeContact
	}
	if req.RequestingLawyerTitle != "" {
		application.RequestingLawyerTitle = &req.RequestingLawyerTitle
	}
	if req.SupervisingLawyerName != "" {
		application.SupervisingLawyerName = &req.SupervisingLawyerName
	}

	if err := s.waiverRepo.CreateWaiverApplication(ctx, application); err != nil {
		return nil, err
	}
	_ = s.createWaiverReviewInbox(ctx, application, approvalID)

	return application, nil
}

func (s *WaiverWorkflowService) GetConflictWaiver(ctx context.Context, conflictCheckID, actorID, actorRole string) (*models.WaiverApplication, error) {
	record, err := s.conflictRepo.GetCheckRecord(ctx, conflictCheckID)
	if err != nil || record == nil {
		return nil, ErrConflictTaskNotFound
	}
	if strconv.FormatUint(uint64(record.UserID), 10) != actorID && !isConflictWaiverViewerRole(actorRole) {
		return nil, fmt.Errorf("%w: only the conflict task owner or a management reviewer may view its waiver", ErrWaiverForbidden)
	}
	applications, err := s.waiverRepo.GetWaiverApplicationsByConflictCheck(ctx, conflictCheckID)
	if err != nil || len(applications) == 0 {
		return nil, ErrWaiverNotFound
	}
	return s.effectiveWaiver(ctx, applications[0])
}

func (s *WaiverWorkflowService) GetWaiver(ctx context.Context, waiverID, actorID, actorRole string) (*models.WaiverApplication, error) {
	application, err := s.waiverRepo.GetWaiverApplication(ctx, waiverID)
	if err != nil {
		return nil, ErrWaiverNotFound
	}
	if application.CreatedBy != actorID && valueOrEmpty(application.AssignedReviewer) != actorID && !isConflictManagementRole(actorRole) {
		return nil, fmt.Errorf("%w: waiver is not accessible to current user", ErrWaiverForbidden)
	}
	return s.effectiveWaiver(ctx, application)
}

func (s *WaiverWorkflowService) DecideWaiver(ctx context.Context, waiverID, actorID, _, _ string, req *WaiverDecisionRequest) (*models.WaiverApplication, error) {
	application, err := s.waiverRepo.GetWaiverApplication(ctx, waiverID)
	if err != nil {
		return nil, ErrWaiverNotFound
	}
	return s.withLockedCheck(ctx, application.ConflictCheckID, func(bound *WaiverWorkflowService) (*models.WaiverApplication, error) {
		return bound.decideWaiver(ctx, application, actorID, req)
	})
}

func (s *WaiverWorkflowService) decideWaiver(ctx context.Context, initial *models.WaiverApplication, actorID string, req *WaiverDecisionRequest) (*models.WaiverApplication, error) {
	application, err := s.waiverRepo.GetWaiverApplication(ctx, initial.ID)
	if err != nil || application.ConflictCheckID != initial.ConflictCheckID {
		return nil, ErrWaiverNotFound
	}
	reviewer, err := s.waiverReviewer(ctx, actorID)
	if err != nil {
		return nil, err
	}
	actorID = strconv.FormatUint(uint64(reviewer.ID), 10)
	if application.CreatedBy == actorID || application.LawyerID == actorID {
		return nil, fmt.Errorf("%w: waiver requester or responsible lawyer cannot approve their own request", ErrWaiverForbidden)
	}
	if valueOrEmpty(application.AssignedReviewer) != actorID && !isConflictManagementRole(reviewer.Role) {
		return nil, fmt.Errorf("%w: only the assigned reviewer or a management reviewer may decide this waiver", ErrWaiverForbidden)
	}
	if application.Status != WaiverStatusUnderReview {
		return nil, errors.New("only an under-review waiver may be decided")
	}

	decision := normalizeWaiverDecision(req.Decision)
	if decision == "" {
		return nil, errors.New("unsupported waiver decision")
	}
	if strings.TrimSpace(req.DecisionReason) == "" {
		return nil, errors.New("decision_reason is required")
	}

	if decision == WaiverDecisionApprove {
		conflictRecord, err := s.conflictRepo.GetCheckRecord(ctx, application.ConflictCheckID)
		if err != nil || conflictRecord == nil {
			return nil, ErrConflictTaskNotFound
		}
		if err := s.checkWaiverEligibility(ctx, conflictRecord); err != nil {
			return nil, err
		}
		caseID := valueOrEmpty(application.CaseID)
		if caseID != "" && req.AuthorizedCaseID != "" && caseID != req.AuthorizedCaseID {
			return nil, &ApprovalConflictGateError{"WAIVER_CASE_MISMATCH", "豁免申请与当前授权案件不一致"}
		}
		if err := enforceWaiverCaseCoverage(ctx, s.db, firstNonEmpty(req.AuthorizedCaseID, caseID), conflictRecord.CheckID); err != nil {
			return nil, err
		}
	}

	// G3: the waiver decision runs the review entry's same-source independence
	// gate — reviewer account status/role, applicant separation,
	// direct-management recusal, and appointment validation — before any
	// decision record is written. Every outcome is gated: a conflicted or
	// unappointed reviewer could equally suppress a valid waiver by rejecting.
	if err := ValidateConflictReviewer(ctx, s.db, application.ConflictCheckID, 0, reviewer.ID, ""); err != nil {
		return nil, err
	}

	now := time.Now()
	comments := req.DecisionComments
	record := &models.WaiverApprovalRecord{
		BaseModel: models.BaseModel{
			ID: uuid.NewString(),
		},
		WaiverApplicationID:    application.ID,
		ApprovalStage:          firstNonEmpty(valueOrEmpty(application.CurrentStage), "COMPLIANCE_REVIEW"),
		ApproverID:             actorID,
		ApproverName:           firstNonEmpty(reviewer.Name, reviewer.Username),
		ApproverRole:           reviewer.Role,
		Decision:               decision,
		DecisionReason:         req.DecisionReason,
		DecisionComments:       optionalString(comments),
		ApprovedConditions:     toModelJSON(req.ApprovedConditions),
		ImposedLimitations:     toModelJSON(req.ImposedLimitations),
		MonitoringRequirements: toModelJSON(req.MonitoringRequirements),
		ReportingRequirements:  toModelJSON(req.ReportingRequirements),
		RiskAssessment:         application.RiskAssessment,
		RiskMitigationPlan:     toModelJSON(req.RiskMitigationPlan),
		FollowUpActions:        toModelJSON(req.FollowUpActions),
		ApprovalDate:           now,
		Status:                 "ACTIVE",
	}
	if decision == WaiverDecisionApprove {
		record.EffectiveDate = &now
		record.ExpiryDate = application.RequestedExpiryDate
		nextReviewAt := now.AddDate(1, 0, 0)
		if application.RequestedExpiryDate != nil && application.RequestedExpiryDate.Before(nextReviewAt) {
			nextReviewAt = *application.RequestedExpiryDate
		}
		record.NextReviewDate = &nextReviewAt
	}
	if err := s.waiverRepo.CreateWaiverApprovalRecord(ctx, record); err != nil {
		return nil, err
	}

	switch decision {
	case WaiverDecisionApprove:
		application.Status = WaiverStatusApproved
		finalStage := "FINAL_APPROVAL"
		application.CurrentStage = &finalStage
	case WaiverDecisionReject:
		application.Status = WaiverStatusRejected
		finalStage := "FINAL_APPROVAL"
		application.CurrentStage = &finalStage
	case WaiverDecisionRequestChanges:
		application.Status = WaiverStatusUnderReview
		stage := "INITIAL_REVIEW"
		application.CurrentStage = &stage
	case WaiverDecisionEscalate:
		application.Status = WaiverStatusUnderReview
		stage := "MANAGEMENT_APPROVAL"
		application.CurrentStage = &stage
	}
	application.UpdatedBy = &actorID

	if err := s.waiverRepo.UpdateWaiverApplication(ctx, application); err != nil {
		return nil, err
	}
	return s.waiverRepo.GetWaiverApplication(ctx, application.ID)
}

func (s *WaiverWorkflowService) waiverReviewer(ctx context.Context, id string) (*models.User, error) {
	n, err := strconv.ParseUint(id, 10, strconv.IntSize)
	if err != nil || n == 0 || s.userRepo == nil {
		return nil, ErrWaiverForbidden
	}
	user, err := s.userRepo.FindByID(ctx, uint(n))
	if err != nil {
		if errors.Is(err, repositories.ErrUserNotFound) {
			return nil, ErrWaiverForbidden
		}
		return nil, err
	}
	if user == nil || user.Status != "active" || !IsConflictReviewRole(user.Role) {
		return nil, ErrWaiverForbidden
	}
	return user, nil
}

func (s *WaiverWorkflowService) resolveWaiverReviewer(ctx context.Context, record *models.ConflictCheckRecord, actorID, ownerID string) string {
	if s.userRepo == nil {
		return ""
	}
	for _, role := range []string{"compliance", "risk_control", "risk", "director", "partner", "conflict_officer", "management"} {
		users, err := s.userRepo.FindByRole(role, 10)
		if err != nil {
			continue
		}
		for _, user := range users {
			candidate := strconv.FormatUint(uint64(user.ID), 10)
			if candidate == actorID || candidate == ownerID {
				continue
			}
			// Same-source recusal pre-filter: a candidate holding a direct
			// management relation with the applicant or the case parties is
			// skipped, mirroring ValidateConflictReviewer's involved-party set.
			if s.db != nil {
				conflicted, recusalErr := waiverReviewerIndependenceConflict(ctx, s.db, record, &user)
				if recusalErr != nil || conflicted {
					continue
				}
			}
			return candidate
		}
	}
	return ""
}

// resolveAssignedWaiverReviewer keeps explicit dispatch on its existing
// fail-closed path. When the page omits the reviewer, the service uses the
// currently active appointment instead of role-based guessing, so one extra
// unappointed compliance account can never capture the assignment.
func (s *WaiverWorkflowService) resolveAssignedWaiverReviewer(ctx context.Context, checkID string, record *models.ConflictCheckRecord, explicitReviewer, actorID, ownerID string) (*models.User, string, error) {
	reviewerID := strings.TrimSpace(explicitReviewer)
	if reviewerID == "" {
		assignment, err := GetActiveConflictReviewerAssignment(ctx, s.db, checkID)
		if err != nil {
			return nil, "", err
		}
		if assignment == nil {
			return nil, "", newConflictReviewerError("REVIEWER_ASSIGNMENT_REQUIRED", "该冲突检测尚未指定独立复核人，请由冲突核查岗或管理合伙人先指定后再申请豁免")
		}
		reviewerID = strconv.FormatUint(uint64(assignment.ReviewerID), 10)
	} else {
		reviewerID = s.resolveWaiverReviewer(ctx, record, actorID, ownerID)
	}
	reviewer, err := s.waiverReviewer(ctx, reviewerID)
	if err != nil {
		return nil, "", err
	}
	return reviewer, reviewerID, err
}

// waiverReviewerIndependenceConflict mirrors the review entry's recusal scope
// (conflict_reviewer_service.go:43–120): the involved-party set is the
// applicant plus the subject case lawyer and creator (or the intake owner),
// and the same hasDirectManagementConflict helper decides. Read failures fail
// closed via the returned error.
func waiverReviewerIndependenceConflict(ctx context.Context, db *gorm.DB, record *models.ConflictCheckRecord, reviewer *models.User) (bool, error) {
	if db == nil || record == nil || reviewer == nil {
		return true, nil
	}
	subject, err := ResolveConflictSubjectContext(ctx, db, record)
	if err != nil {
		return true, err
	}
	involvedIDs := []uint{record.UserID}
	if subject.CaseID > 0 {
		var caseModel models.Case
		if err := db.WithContext(ctx).Select("id", "lawyer_id", "created_by").Where("id = ? AND deleted_at IS NULL", subject.CaseID).First(&caseModel).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return true, newConflictReviewerError("CASE_CONTEXT_UNAVAILABLE", "无法确认冲突检测对应的案件负责人，已阻止豁免处理")
			}
			return true, err
		}
		if caseModel.LawyerID > 0 {
			involvedIDs = append(involvedIDs, caseModel.LawyerID)
		}
		if createdBy, parseErr := strconv.ParseUint(strings.TrimSpace(caseModel.CreatedBy), 10, 32); parseErr == nil && createdBy > 0 {
			involvedIDs = append(involvedIDs, uint(createdBy))
		}
	} else if subject.IntakeID != "" {
		ownerID, intakeErr := conflictIntakeOwnerID(ctx, db, subject.IntakeID)
		if intakeErr != nil {
			return true, intakeErr
		}
		if ownerID > 0 {
			involvedIDs = append(involvedIDs, ownerID)
		}
	}
	return hasDirectManagementConflict(db.WithContext(ctx), *reviewer, involvedIDs), nil
}

// ensureWaiverReviewerAppointment connects waiver dispatch to the review
// chain's appointment source. Authorized review/business-management actors
// appoint through AssignConflictReviewer, which enforces role, account status,
// applicant separation, and direct-management recusal before writing the
// auditable assignment. Any other requester — typically the applying lawyer —
// may only proceed with an existing active appointment for the same reviewer;
// the gate never invents an appointment on their behalf.
func (s *WaiverWorkflowService) ensureWaiverReviewerAppointment(ctx context.Context, checkID string, record *models.ConflictCheckRecord, reviewer *models.User, actorID, actorRole string) error {
	if s.db == nil {
		return newConflictReviewerError("REVIEWER_GATE_UNAVAILABLE", "独立复核服务未初始化，已阻止豁免分派")
	}
	actorUID, err := strconv.ParseUint(strings.TrimSpace(actorID), 10, 32)
	if err != nil || actorUID == 0 {
		return newConflictReviewerError("REVIEWER_ASSIGNMENT_FORBIDDEN", "豁免分派缺少可验证的指定人身份，已阻止")
	}
	actor := AuthActor{UserID: uint(actorUID), Role: actorRole}
	if IsConflictReviewRole(actor.Role) || IsBusinessMatterManagementRole(actor.Role) {
		_, err := AssignConflictReviewer(ctx, s.db, actor, checkID, ConflictReviewerAssignmentInput{
			ReviewerID:         reviewer.ID,
			RecusalDeclared:    true,
			IndependenceReason: "豁免分派复用独立复核任命校验（同源直接管理关系回避与任命记录）",
		})
		return err
	}
	assignment, err := GetActiveConflictReviewerAssignment(ctx, s.db, checkID)
	if err != nil {
		return err
	}
	if assignment == nil {
		return newConflictReviewerError("REVIEWER_ASSIGNMENT_REQUIRED", "该冲突检测尚未指定独立复核人，请由冲突核查岗或管理合伙人先指定后再申请豁免")
	}
	if assignment.ReviewerID != reviewer.ID {
		return newConflictReviewerError("REVIEWER_ASSIGNMENT_MISMATCH", "豁免分派对象与最新独立复核任命不一致，已阻止")
	}
	if !assignment.RecusalDeclared {
		return newConflictReviewerError("REVIEWER_RECUSAL_REQUIRED", "已任命复核人尚未完成回避与独立性声明，不能处理豁免")
	}
	// Re-run the same-source recusal at dispatch time: a management relation
	// may have changed since the appointment was recorded.
	conflicted, err := waiverReviewerIndependenceConflict(ctx, s.db, record, reviewer)
	if err != nil {
		return err
	}
	if conflicted {
		return newConflictReviewerError("REVIEWER_CONFLICTED", "复核人与申请人或承办律师存在直接管理关系，必须回避")
	}
	return nil
}

func (s *WaiverWorkflowService) effectiveWaiver(ctx context.Context, application *models.WaiverApplication) (*models.WaiverApplication, error) {
	if application == nil || application.Status != WaiverStatusApproved {
		return application, nil
	}
	view := *application
	now := time.Now()
	if application.RequestedExpiryDate != nil && !application.RequestedExpiryDate.After(now) {
		view.Status = WaiverStatusExpired
		return &view, nil
	}
	records, err := s.waiverRepo.GetWaiverApprovalRecords(ctx, application.ID)
	if err != nil {
		return nil, err
	}
	// A legacy approval without a current signed decision and a review date
	// cannot establish a usable exception.
	if len(records) == 0 || records[0] == nil || records[0].Decision != WaiverDecisionApprove || records[0].Status != "ACTIVE" {
		view.Status = WaiverStatusReviewOverdue
		return &view, nil
	}
	approval := records[0]
	if approval.ExpiryDate != nil && !approval.ExpiryDate.After(now) {
		view.Status = WaiverStatusExpired
		return &view, nil
	}
	if approval.NextReviewDate == nil || !approval.NextReviewDate.After(now) {
		view.Status = WaiverStatusReviewOverdue
		return &view, nil
	}
	return application, nil
}

func isConflictManagementRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "admin", "super_admin", "director", "partner", "compliance", "risk", "risk_control", "management":
		return true
	default:
		return false
	}
}

func isConflictWaiverViewerRole(role string) bool {
	return isConflictManagementRole(role) || strings.EqualFold(strings.TrimSpace(role), "conflict_officer")
}

func (s *WaiverWorkflowService) createWaiverReviewInbox(ctx context.Context, application *models.WaiverApplication, approvalID string) error {
	if s.inboxRepo == nil {
		return nil
	}
	reviewerID, err := strconv.ParseUint(valueOrEmpty(application.AssignedReviewer), 10, 32)
	if err != nil || reviewerID == 0 {
		return nil
	}

	content := fmt.Sprintf("豁免申请 %s 已提交，请评估冲突检查 %s。", application.ApplicationNumber, application.ConflictCheckID)
	if approvalID != "" {
		content += " 关联审批：" + approvalID
	}

	return s.inboxRepo.Create(ctx, &models.InboxItem{
		UserID:      uint(reviewerID),
		SourceType:  "waiver",
		SourceID:    0,
		Title:       truncateInboxTitle("豁免评估待审批：" + application.ConflictSummary),
		Content:     content,
		Priority:    waiverPriorityToInbox(application.ReviewPriority),
		DueDate:     application.ReviewDeadline,
		DueDateType: "waiver_review",
	})
}

func buildConflictSummary(req *CreateWaiverRequest, record *models.ConflictCheckRecord) string {
	if strings.TrimSpace(req.ConflictSummary) != "" {
		return req.ConflictSummary
	}
	if record != nil {
		return fmt.Sprintf("案件 %s 的冲突检查结果需要豁免评估", record.CaseName)
	}
	return "冲突检查结果需要豁免评估"
}

func buildWaiverRiskAssessment(req *CreateWaiverRequest, record *models.ConflictCheckRecord) models.JSON {
	if len(req.RiskAssessment) > 0 {
		return toModelJSON(req.RiskAssessment)
	}
	if record != nil && record.CheckResult != nil {
		if value, ok := record.CheckResult["riskAssessment"]; ok {
			return toModelJSON(value)
		}
		return models.JSON{"riskLevel": record.RiskLevel, "hasConflict": record.HasConflict}
	}
	return models.JSON{"riskLevel": "MEDIUM"}
}

func conflictRecordValue(record *models.ConflictCheckRecord, field string) string {
	if record == nil {
		return ""
	}
	switch field {
	case "client_id":
		return record.ClientID
	default:
		return ""
	}
}

func conflictRecordUserID(record *models.ConflictCheckRecord) string {
	if record == nil || record.UserID == 0 {
		return ""
	}
	return strconv.FormatUint(uint64(record.UserID), 10)
}

func conflictRecordDecisionStatus(record *models.ConflictCheckRecord) string {
	if record == nil || record.CheckResult == nil {
		return ""
	}
	decision, ok := record.CheckResult["decision"].(map[string]interface{})
	if !ok {
		if typed, typedOK := record.CheckResult["decision"].(models.JSON); typedOK {
			decision = map[string]interface{}(typed)
		}
	}
	return strings.ToUpper(strings.TrimSpace(fmt.Sprint(decision["status"])))
}

// conflictRecordHasNonWaivableDirectConflict keeps the hard policy boundary in
// the waiver service. A UI must not be able to turn a confirmed adverse-party
// conflict into an exception request merely by posting a waiver payload.
func conflictRecordHasNonWaivableDirectConflict(record *models.ConflictCheckRecord) bool {
	if record == nil {
		return false
	}
	return containsNonWaivableDirectConflict(record.CheckResult)
}

func containsNonWaivableDirectConflict(value interface{}) bool {
	switch typed := value.(type) {
	case models.JSON:
		return containsNonWaivableDirectConflict(map[string]interface{}(typed))
	case map[string]interface{}:
		ruleCode := strings.ToUpper(strings.TrimSpace(fmt.Sprint(firstJSONValue(typed, "ruleCode", "rule_code"))))
		if ruleCode == "DIRECT_ADVERSE_CURRENT_CLIENT" || ruleCode == "STRUCTURED_IDENTITY_EXACT" || ruleCode == "DIRECT_CONFLICT" {
			return true
		}
		conflictType := strings.ToUpper(strings.TrimSpace(fmt.Sprint(firstJSONValue(typed, "conflictType", "conflict_type"))))
		if strings.Contains(conflictType, "DIRECT") || strings.Contains(conflictType, "直接冲突") {
			return true
		}
		matchType := strings.ToUpper(strings.TrimSpace(fmt.Sprint(firstJSONValue(typed, "matchType", "match_type"))))
		partyRole := strings.ToUpper(strings.TrimSpace(fmt.Sprint(firstJSONValue(typed, "partyRole", "party_role"))))
		historicalRole := strings.ToUpper(strings.TrimSpace(fmt.Sprint(firstJSONValue(typed, "historicalRole", "historical_role"))))
		if matchType == "EXACT" && partyRole == "OPPOSING_PARTY" && historicalRole == "CLIENT" {
			return true
		}
		for _, child := range typed {
			if containsNonWaivableDirectConflict(child) {
				return true
			}
		}
	case []interface{}:
		for _, child := range typed {
			if containsNonWaivableDirectConflict(child) {
				return true
			}
		}
	}
	return false
}

func firstJSONValue(values map[string]interface{}, keys ...string) interface{} {
	for _, key := range keys {
		if value, ok := values[key]; ok && value != nil {
			return value
		}
	}
	return nil
}

func normalizeWaiverDecision(decision string) string {
	switch strings.ToUpper(strings.TrimSpace(decision)) {
	case "APPROVE":
		return WaiverDecisionApprove
	case "REJECT", "REJECTED":
		return WaiverDecisionReject
	case "REQUEST_CHANGES", "CHANGE", "CHANGES":
		return WaiverDecisionRequestChanges
	case "ESCALATE":
		return WaiverDecisionEscalate
	default:
		return ""
	}
}

func allowedWaiverValue(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}

func waiverPriorityToInbox(priority string) string {
	switch strings.ToUpper(priority) {
	case "URGENT":
		return "critical"
	case "HIGH":
		return "high"
	case "LOW":
		return "low"
	default:
		return "medium"
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func optionalString(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func waiverTimePtr(value time.Time) *time.Time {
	return &value
}
