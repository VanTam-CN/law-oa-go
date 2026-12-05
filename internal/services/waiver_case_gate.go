package services

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func enforceWaiverCaseCoverage(ctx context.Context, db *gorm.DB, caseID, checkID string) error {
	if caseID == "" {
		return nil
	}
	id, err := strconv.ParseUint(caseID, 10, 32)
	if err != nil || id == 0 || db == nil {
		return &ApprovalConflictGateError{"WAIVER_CASE_CONTEXT_INVALID", "无法核验豁免关联的案件"}
	}
	var row struct{ ConflictCheckID, ConflictCoverageStatus string }
	query := db.WithContext(ctx).Table("cases").Select("conflict_check_id, conflict_coverage_status")
	if db.Dialector.Name() == "postgres" {
		// Subject changes take the case lock first. Never wait in reverse lock order.
		query = query.Clauses(clause.Locking{Strength: "SHARE", Options: "NOWAIT"})
	}
	err = query.Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &ApprovalConflictGateError{"WAIVER_CASE_CONTEXT_INVALID", "豁免关联案件已不可用"}
	}
	if err != nil {
		var state interface{ SQLState() string }
		if errors.As(err, &state) && state.SQLState() == "55P03" {
			return &ApprovalConflictGateError{"WAIVER_CASE_BUSY", "案件正在更新，请稍后重试"}
		}
		return err
	}
	if checkID == "" || row.ConflictCheckID != checkID {
		return &ApprovalConflictGateError{"WAIVER_CASE_CHECK_MISMATCH", "案件当前关联的检测回执已变化，请重新核对"}
	}
	if !strings.EqualFold(strings.TrimSpace(row.ConflictCoverageStatus), ConflictCoverageComplete) {
		return &ApprovalConflictGateError{"CONFLICT_COVERAGE_INCOMPLETE", "正式案件的冲突检索覆盖不足，不能批准豁免"}
	}
	return nil
}
