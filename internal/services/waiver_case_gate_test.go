package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"law-oa-go/internal/models"
)

func newWaiverCaseGateFixture(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupSQLiteForConflictDetection(t)

	return db
}

func TestEnforceWaiverCaseCoverageFailsClosedOnRestrictedCase(t *testing.T) {
	db := newWaiverCaseGateFixture(t)
	require.NoError(t, db.Create(&models.Case{
		ID: 910001, CaseNumber: "GATE-CASE", Title: "受限案件",
		ClientID: 1, LawyerID: 7, CaseType: "civil", Status: "active",
		ConflictCheckID:        "legacy-complete-receipt",
		ConflictCoverageStatus: "COVERAGE_LIMITED",
	}).Error)

	err := enforceWaiverCaseCoverage(context.Background(), db, "910001", "legacy-complete-receipt")

	require.Error(t, err)
	gate, ok := err.(*ApprovalConflictGateError)
	require.True(t, ok)
	assert.Equal(t, "CONFLICT_COVERAGE_INCOMPLETE", gate.Code)
}

func TestEnforceWaiverCaseCoverageAcceptsOnlyCurrentCompleteBinding(t *testing.T) {
	db := newWaiverCaseGateFixture(t)
	require.NoError(t, db.Create(&models.Case{
		ID: 910002, CaseNumber: "GATE-CASE-OK", Title: "完整覆盖案件",
		ClientID: 1, LawyerID: 7, CaseType: "civil", Status: "active",
		ConflictCheckID:        "current-complete-receipt",
		ConflictCoverageStatus: "COMPLETE",
	}).Error)

	require.NoError(t, enforceWaiverCaseCoverage(context.Background(), db, "910002", "current-complete-receipt"))
}
