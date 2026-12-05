package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"law-oa-go/internal/common"
	"law-oa-go/internal/services"
)

type WaiverHandler struct {
	waiverService *services.WaiverWorkflowService
	db            *gorm.DB
	authz         *services.AuthorizationService
}

func NewWaiverHandler(waiverService *services.WaiverWorkflowService) *WaiverHandler {
	return &WaiverHandler{waiverService: waiverService}
}

func NewWaiverHandlerWithAuthorization(waiverService *services.WaiverWorkflowService, db *gorm.DB, authz *services.AuthorizationService) *WaiverHandler {
	return &WaiverHandler{waiverService: waiverService, db: db, authz: authz}
}

// authorizeConflictTask applies the same case-context and ethical-wall gate
// as the conflict result handlers. Waiver payloads contain sensitive conflict
// facts, so the waiver endpoint must not become a disclosure or write side
// channel.
func (h *WaiverHandler) authorizeConflictTask(c *gin.Context, taskID string) string {
	if h.db == nil || h.authz == nil {
		common.NewAPIError(c, http.StatusServiceUnavailable, "CONFLICT_CONTEXT_AUTHZ_UNAVAILABLE", "冲突案件权限服务未初始化，已阻止豁免操作")
		return ""
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		common.APIBadRequest(c, "冲突检测任务ID不能为空")
		return ""
	}
	var record struct {
		// Read the JSON column in its database representation. The business JSON
		// map type is useful after decoding, but is not portable across GORM's
		// SQLite and PostgreSQL scanners when used in an ad-hoc projection.
		SearchParameters []byte `gorm:"column:search_parameters"`
	}
	if err := h.db.WithContext(c.Request.Context()).Table("conflict_check_records").Where("check_id = ?", taskID).Take(&record).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.APINotFound(c, "冲突检测任务不存在")
			return ""
		}
		common.APIInternalServerError(c, "读取冲突检测案件上下文失败", err.Error())
		return ""
	}
	caseIDText := subjectCaseIDFromAggregateSearchParameters(record.SearchParameters)
	if caseIDText == "" || caseIDText == "0" {
		var caseIDs []uint
		if err := h.db.WithContext(c.Request.Context()).Table("cases").Where("conflict_check_id = ? AND deleted_at IS NULL", taskID).Limit(2).Pluck("id", &caseIDs).Error; err != nil {
			common.NewAPIError(c, http.StatusConflict, "CASE_CONTEXT_REQUIRED", "冲突检测缺少可验证的案件上下文，已阻止豁免操作")
			return ""
		}
		if len(caseIDs) != 1 {
			common.NewAPIError(c, http.StatusConflict, "CASE_CONTEXT_REQUIRED", "冲突检测缺少可验证的案件上下文，已阻止豁免操作")
			return ""
		}
		caseIDText = strconv.FormatUint(uint64(caseIDs[0]), 10)
	}
	caseID, err := strconv.ParseUint(caseIDText, 10, 32)
	if err != nil || caseID == 0 {
		common.NewAPIError(c, http.StatusConflict, "CASE_CONTEXT_INVALID", "冲突检测案件上下文无效，已阻止豁免操作")
		return ""
	}
	actor, ok := currentAuthActor(c)
	if !ok {
		return ""
	}
	allowed, authErr := h.authz.CanReadConflictContext(c.Request.Context(), actor, uint(caseID))
	if authErr != nil {
		common.APIInternalServerError(c, "案件权限校验失败", authErr.Error())
		return ""
	}
	if !allowed {
		forbidObjectAccess(c)
		return ""
	}
	return caseIDText
}

// Resolve the waiver's task without refreshing its status before case authorization.
func (h *WaiverHandler) authorizeWaiverTask(c *gin.Context, id string) string {
	if h.db == nil {
		common.NewAPIError(c, http.StatusServiceUnavailable, "CONFLICT_CONTEXT_AUTHZ_UNAVAILABLE", "案件权限服务暂时不可用")
		return ""
	}
	var row struct{ ConflictCheckID string }
	err := h.db.WithContext(c.Request.Context()).Table("waiver_applications").Select("conflict_check_id").
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		common.APINotFound(c, "豁免申请不存在")
		return ""
	}
	if err != nil {
		common.APIInternalServerError(c, "读取豁免关联回执失败")
		return ""
	}
	return h.authorizeConflictTask(c, row.ConflictCheckID)
}

func (h *WaiverHandler) bindWaiverCase(c *gin.Context, req *services.CreateWaiverRequest) bool {
	caseID := h.authorizeConflictTask(c, req.ConflictCheckID)
	if caseID == "" {
		return false
	}
	if req.CaseID != "" && strings.TrimSpace(req.CaseID) != caseID {
		common.NewAPIError(c, http.StatusConflict, "WAIVER_CASE_MISMATCH", "申请案件与检测回执不一致")
		return false
	}
	req.CaseID = caseID
	return true
}

func (h *WaiverHandler) CreateWaiverRequest(c *gin.Context) {
	approvalID := c.Param("id")
	var req services.CreateWaiverRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.APIBadRequest(c, "请求参数错误", err.Error())
		return
	}
	if h.db == nil {
		common.NewAPIError(c, http.StatusServiceUnavailable, "APPROVAL_AUTHZ_UNAVAILABLE", "审批记录暂时不可核验")
		return
	}
	approval, err := services.NewApprovalService(h.db.WithContext(c.Request.Context())).GetApprovalForAuthorization(contextUserID(c), approvalID)
	if err != nil {
		if strings.Contains(err.Error(), "无权") {
			forbidObjectAccess(c)
		} else {
			common.APIInternalServerError(c, "读取审批记录失败")
		}
		return
	}
	if approval == nil {
		common.APINotFound(c, "审批记录不存在")
		return
	}
	boundCheckID := approvalConflictCheckID(approval)
	if boundCheckID == "" || (req.ConflictCheckID != "" && strings.TrimSpace(req.ConflictCheckID) != boundCheckID) {
		common.NewAPIError(c, http.StatusConflict, "WAIVER_APPROVAL_CHECK_MISMATCH", "审批关联的检测回执缺失或与申请不一致")
		return
	}
	req.ConflictCheckID = boundCheckID
	if !h.bindWaiverCase(c, &req) {
		return
	}

	userID := contextUserID(c)
	userName := contextUserName(c)
	application, err := h.waiverService.CreateWaiver(c.Request.Context(), approvalID, userID, userName, contextUserRole(c), &req)
	if err != nil {
		if writeWaiverGateError(c, err) {
			return
		}
		var reviewerErr *services.ConflictReviewerError
		if errors.As(err, &reviewerErr) {
			writeConflictReviewerError(c, err)
			return
		}
		if errors.Is(err, services.ErrWaiverForbidden) {
			common.NewAPIError(c, http.StatusForbidden, "WAIVER_FORBIDDEN", "无权创建或自批该豁免申请")
			return
		}
		common.APIBadRequest(c, "创建豁免申请失败", err.Error())
		return
	}

	common.APISuccess(c, application)
}

func (h *WaiverHandler) CreateConflictWaiverRequest(c *gin.Context) {
	taskID := strings.TrimSpace(c.Param("task_id"))
	if taskID == "" {
		common.APIBadRequest(c, "冲突检测任务ID不能为空")
		return
	}
	var req services.CreateWaiverRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.APIBadRequest(c, "请求参数错误", err.Error())
		return
	}
	req.ConflictCheckID = taskID
	if !h.bindWaiverCase(c, &req) {
		return
	}
	application, err := h.waiverService.CreateWaiver(c.Request.Context(), "", contextUserID(c), contextUserName(c), contextUserRole(c), &req)
	if err != nil {
		if writeWaiverGateError(c, err) {
			return
		}
		var reviewerErr *services.ConflictReviewerError
		if errors.As(err, &reviewerErr) {
			writeConflictReviewerError(c, err)
			return
		}
		if errors.Is(err, services.ErrWaiverForbidden) {
			common.NewAPIError(c, http.StatusForbidden, "WAIVER_FORBIDDEN", "无权创建或自批该豁免申请")
			return
		}
		if errors.Is(err, services.ErrConflictTaskNotFound) {
			common.APINotFound(c, "冲突检测任务不存在")
			return
		}
		common.APIBadRequest(c, "创建豁免申请失败", err.Error())
		return
	}
	common.APISuccess(c, application)
}

func (h *WaiverHandler) GetConflictWaiverRequest(c *gin.Context) {
	taskID := strings.TrimSpace(c.Param("task_id"))
	if h.authorizeConflictTask(c, taskID) == "" {
		return
	}
	application, err := h.waiverService.GetConflictWaiver(c.Request.Context(), taskID, contextUserID(c), contextUserRole(c))
	if err != nil {
		if errors.Is(err, services.ErrWaiverForbidden) {
			common.NewAPIError(c, http.StatusForbidden, "WAIVER_FORBIDDEN", "无权查看该豁免申请")
			return
		}
		if errors.Is(err, services.ErrConflictTaskNotFound) {
			common.APINotFound(c, "冲突检测任务不存在")
			return
		}
		if errors.Is(err, services.ErrWaiverNotFound) {
			common.NewAPIError(c, http.StatusNotFound, "WAIVER_NOT_FOUND", "该冲突检测暂无豁免申请")
			return
		}
		common.APIInternalServerError(c, "获取豁免申请失败", err.Error())
		return
	}
	common.APISuccess(c, application)
}

func (h *WaiverHandler) GetWaiverRequest(c *gin.Context) {
	waiverID := c.Param("id")
	if waiverID == "" {
		common.APIBadRequest(c, "豁免申请ID不能为空")
		return
	}

	if h.authorizeWaiverTask(c, waiverID) == "" {
		return
	}
	application, err := h.waiverService.GetWaiver(c.Request.Context(), waiverID, contextUserID(c), contextUserRole(c))
	if err != nil {
		if errors.Is(err, services.ErrWaiverForbidden) {
			common.NewAPIError(c, http.StatusForbidden, "WAIVER_FORBIDDEN", "无权查看该豁免申请")
			return
		}
		if errors.Is(err, services.ErrWaiverNotFound) {
			common.APINotFound(c, "豁免申请不存在")
			return
		}
		common.APIInternalServerError(c, "获取豁免申请失败", err.Error())
		return
	}

	common.APISuccess(c, application)
}

func (h *WaiverHandler) DecideWaiverRequest(c *gin.Context) {
	waiverID := c.Param("id")
	if waiverID == "" {
		common.APIBadRequest(c, "豁免申请ID不能为空")
		return
	}

	var req services.WaiverDecisionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.APIBadRequest(c, "请求参数错误", err.Error())
		return
	}
	req.AuthorizedCaseID = h.authorizeWaiverTask(c, waiverID)
	if req.AuthorizedCaseID == "" {
		return
	}

	application, err := h.waiverService.DecideWaiver(c.Request.Context(), waiverID, contextUserID(c), contextUserName(c), contextUserRole(c), &req)
	if err != nil {
		if writeWaiverGateError(c, err) {
			return
		}
		var reviewerErr *services.ConflictReviewerError
		if errors.As(err, &reviewerErr) {
			writeConflictReviewerError(c, err)
			return
		}
		if errors.Is(err, services.ErrWaiverForbidden) {
			common.NewAPIError(c, http.StatusForbidden, "WAIVER_FORBIDDEN", "申请人不得自批，且只有指定复核人或管理人员可以处理豁免")
			return
		}
		if errors.Is(err, services.ErrWaiverNotFound) {
			common.APINotFound(c, "豁免申请不存在")
			return
		}
		common.APIBadRequest(c, "处理豁免决定失败", err.Error())
		return
	}

	common.APISuccess(c, application)
}

func writeWaiverGateError(c *gin.Context, err error) bool {
	var gate *services.ApprovalConflictGateError
	if !errors.As(err, &gate) {
		return false
	}
	common.NewAPIError(c, http.StatusConflict, gate.Code, gate.Message)
	return true
}

func contextUserRole(c *gin.Context) string {
	return strings.ToLower(strings.TrimSpace(c.GetString("role")))
}

func contextUserID(c *gin.Context) string {
	value, exists := c.Get("user_id")
	if !exists {
		return "0"
	}
	switch v := value.(type) {
	case uint:
		return strconv.FormatUint(uint64(v), 10)
	case int:
		return strconv.Itoa(v)
	case float64:
		return strconv.FormatInt(int64(v), 10)
	case string:
		if v != "" {
			return v
		}
	}
	return "0"
}

func contextUserName(c *gin.Context) string {
	value, exists := c.Get("username")
	if !exists {
		return "未知用户"
	}
	if name, ok := value.(string); ok && name != "" {
		return name
	}
	return "未知用户"
}
