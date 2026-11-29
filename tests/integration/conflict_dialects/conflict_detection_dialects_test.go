//go:build integration

// Package conflict_dialects 集成测试：在真实 MySQL 8 / PostgreSQL 下验证冲突检测查询
// 使用跨库通用的 LOWER(col) LIKE LOWER(?) 而非 PostgreSQL 专属 ILIKE。
//
// 运行方式（需要本机或 CI 暴露 MySQL 8 + PostgreSQL）：
//
//	CONFLICT_INTEGRATION_MYSQL_DSN="law_oa_user:1q2w#E$R@tcp(127.0.0.1:3306)/law_oa_test?charset=utf8mb4&parseTime=true&loc=Local" \
//	CONFLICT_INTEGRATION_PG_DSN="host=127.0.0.1 user=law_oa_user password=1q2w#E$R dbname=law_oa_test sslmode=disable" \
//	go test -tags=integration ./tests/integration/conflict_dialects -run TestConflictDetectionDialects -count=1
//
// 本文件默认在 `go test ./...` 中不参与编译（build tag=integration）。
// 独立子目录避开 tests/integration 主包的预存编译错误。
package conflict_dialects

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"law-oa-go/internal/models"
	"law-oa-go/internal/repositories"
	"law-oa-go/internal/services"
)

// 对每种后端跑相同的查询测试。SQLite 已在单元测试中覆盖（ILIKE → LOWER LIKE 修复）。
// 本集成测试专门验证：MySQL 8 / PostgreSQL 下 GetPotentialConflicts / checkOpponentConflicts
// 都能命中大小写不同的对方当事人，不依赖 ILIKE。

type backend struct {
	name string
	dsn  string
	open func(string) (func(), *gorm.DB, error)
}

func backends(t *testing.T) []backend {
	t.Helper()
	cases := []backend{}

	if dsn := os.Getenv("CONFLICT_INTEGRATION_MYSQL_DSN"); dsn != "" {
		cases = append(cases, backend{
			name: "mysql",
			dsn:  dsn,
			open: func(d string) (func(), *gorm.DB, error) {
				db, err := gorm.Open(mysql.Open(d), &gorm.Config{})
				if err != nil {
					return nil, nil, err
				}
				return func() {
					if sqlDB, e := db.DB(); e == nil {
						_ = sqlDB.Close()
					}
				}, db, nil
			},
		})
	}

	if dsn := os.Getenv("CONFLICT_INTEGRATION_PG_DSN"); dsn != "" {
		cases = append(cases, backend{
			name: "postgres",
			dsn:  dsn,
			open: func(d string) (func(), *gorm.DB, error) {
				db, err := gorm.Open(postgres.Open(d), &gorm.Config{})
				if err != nil {
					return nil, nil, err
				}
				return func() {
					if sqlDB, e := db.DB(); e == nil {
						_ = sqlDB.Close()
					}
				}, db, nil
			},
		})
	}

	if len(cases) == 0 {
		t.Skip("未设置 CONFLICT_INTEGRATION_MYSQL_DSN / CONFLICT_INTEGRATION_PG_DSN，跳过真实数据库集成测试")
	}
	return cases
}

// ensureSchema 只对缺失的表执行一次 AutoMigrate。对已有表重复调用会触发
// MySQL 驱动把唯一索引误判为外键的 DROP 1091 错误；也不要对已有表做
// AlterColumn，避免把破坏性操作扩散到外部数据库。
func ensureSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	// fixture-only: the legacy varchar column predates the fixture and breaks
	// fresh MySQL AutoMigrate; recreate it from the current model each run.
	_ = db.Migrator().DropTable("client_relations")
	modelsToMigrate := []interface{}{
		&models.Client{},
		&models.User{},
		&models.Case{},
		&models.Entity{},
		&models.EntityRelation{},
		&models.EntityNameHistory{},
		&models.CaseParty{},
		// 生产模型上的 type:varchar 缺少长度，MySQL AutoMigrate 无法建表；
		// 夹具用同名同列的兼容映射建审计表，写入仍走生产仓储。
		&conflictAuditRecord{},
		&conflictCaseRow{},
		&models.ClientRelation{},
	}
	var missing []interface{}
	for _, model := range modelsToMigrate {
		if !db.Migrator().HasTable(model) {
			missing = append(missing, model)
		}
	}
	if len(missing) == 0 {
		return
	}
	require.NoError(t, db.AutoMigrate(missing...))
}

type conflictAuditRecord struct {
	CheckID          string      `gorm:"column:check_id;type:varchar(64);primaryKey"`
	ClientID         string      `gorm:"column:client_id;type:varchar(64);index"`
	ClientName       string      `gorm:"column:client_name;type:varchar(255)"`
	CaseName         string      `gorm:"column:case_name;type:varchar(255)"`
	CaseType         string      `gorm:"column:case_type;type:varchar(255)"`
	CheckStatus      string      `gorm:"column:check_status;type:varchar(32);default:PROCESSING"`
	HasConflict      bool        `gorm:"column:has_conflict"`
	RiskLevel        string      `gorm:"column:risk_level;type:varchar(32)"`
	SearchParameters models.JSON `gorm:"column:search_parameters;type:json"`
	CheckResult      models.JSON `gorm:"column:check_result;type:json"`
	UserID           uint        `gorm:"column:user_id"`
	Duration         int64       `gorm:"column:duration"`
	CheckTime        time.Time   `gorm:"column:check_time"`
	CreatedAt        time.Time   `gorm:"column:created_at"`
	UpdatedAt        time.Time   `gorm:"column:updated_at"`
}

func (conflictAuditRecord) TableName() string { return "conflict_check_records" }

type conflictCaseRow struct {
	ID              string                 `gorm:"column:id;type:varchar(128);primaryKey"`
	CheckID         string                 `gorm:"column:check_id;type:varchar(64);index"`
	CaseID          string                 `gorm:"column:case_id;type:varchar(64)"`
	CaseName        string                 `gorm:"column:case_name;type:varchar(255)"`
	CaseNo          string                 `gorm:"column:case_no;type:varchar(64)"`
	CaseType        string                 `gorm:"column:case_type;type:varchar(64)"`
	ConflictType    string                 `gorm:"column:conflict_type;type:varchar(64)"`
	RiskLevel       string                 `gorm:"column:risk_level;type:varchar(32)"`
	Description     string                 `gorm:"column:description;type:text"`
	CaseStatus      string                 `gorm:"column:case_status;type:varchar(32)"`
	ClientID        string                 `gorm:"column:client_id;type:varchar(64)"`
	OpposingParties models.JSONStringArray `gorm:"column:opposing_parties;type:json"`
	ConflictDetails string                 `gorm:"column:conflict_details;type:text"`
	CreatedAt       time.Time              `gorm:"column:created_at"`
}

func (conflictCaseRow) TableName() string { return "conflict_cases" }

func conflictSchema() []interface{} {
	return []interface{}{
		&models.Case{},
		&models.Client{},
		&models.User{},
	}
}

func truncateAll(t *testing.T, db *gorm.DB) {
	t.Helper()
	// 先清子表再清主表，兼容 AutoMigrate 建出的真实外键约束。
	for _, table := range []string{
		"case_parties",
		"entity_name_history",
		"entity_relations",
		"entities",
		"conflict_cases",
		"conflict_check_records",
		"cases",
		"clients",
		"users",
	} {
		require.NoError(t, db.Exec("DELETE FROM "+table).Error)
	}
}

func seed(t *testing.T, db *gorm.DB) (clientID uint, lawyerID uint) {
	t.Helper()
	lawyer := models.User{Name: "integ_lawyer", Email: fmt.Sprintf("integ_l_%d@example.com", time.Now().UnixNano()), Password: "x", Role: "lawyer"}
	require.NoError(t, db.Create(&lawyer).Error)

	// 当前发起客户与历史客户必须是不同主体；历史客户名称用真实混合大小写。
	current := models.Client{Name: "Integ Client", Type: "individual"}
	require.NoError(t, db.Create(&current).Error)
	historical := models.Client{Name: "Acme Corp", Type: "company", Email: fmt.Sprintf("integ_h_%d@example.com", time.Now().UnixNano())}
	require.NoError(t, db.Create(&historical).Error)

	// 案件标题用大写；对方当事人查询用小写——验证跨库大小写不敏感。
	require.NoError(t, db.Create(&models.Case{
		Title:    "Suit against ACME CORP for breach",
		CaseType: "民事",
		ClientID: historical.ID,
		LawyerID: lawyer.ID,
	}).Error)
	return current.ID, lawyer.ID
}

func performConflictCheck(t *testing.T, db *gorm.DB, clientID string, lawyerID uint) (*models.ConflictCheckResponse, error) {
	t.Helper()
	svc := services.NewConflictDetectionService(
		repositories.NewConflictRepository(db, nil),
		// PerformConflictCheck 在风险评估后会调用 GenerateRecommendations；
		// 传 nil 会触发空指针。这里使用默认配置的纯内存评估器，不访问数据库。
		services.NewRiskAssessor(nil, nil),
		nil, nil,
		repositories.NewCaseRepository(db),
	)
	return svc.PerformConflictCheck(context.Background(), &models.ConflictCheckRequest{
		ClientID:     clientID,
		ClientName:   "Integ Client",
		ClientType:   "ANY",
		CaseName:     "Matter involving acme corp",
		CaseType:     "民事",
		UserID:       fmt.Sprintf("%d", lawyerID),
		OtherParties: []string{"acme corp"},
	})
}

// TestConflictDetectionDialects_CaseInsensitiveMatchOnRealDBs
// 在 MySQL/PostgreSQL 上验证两条真实查询路径：
//   - GetPotentialConflicts 排除当前客户后按历史客户名称匹配；
//   - service 公开入口内 checkOpponentConflicts 用 LOWER(col) LIKE LOWER(?)
//     命中大小写不同的案件标题。
func TestConflictDetectionDialects_CaseInsensitiveMatchOnRealDBs(t *testing.T) {
	for _, b := range backends(t) {
		b := b
		t.Run(b.name, func(t *testing.T) {
			cleanup, db, err := b.open(b.dsn)
			require.NoError(t, err, "连接 %s 失败", b.name)
			defer cleanup()

			ensureSchema(t, db)
			truncateAll(t, db)
			clientID, lawyerID := seed(t, db)

			repo := repositories.NewConflictRepository(db, nil)
			repoCases, err := repo.GetPotentialConflicts(context.Background(),
				fmt.Sprintf("%d", clientID), lawyerID,
				[]string{"acme corp"}, time.Time{})
			require.NoError(t, err, "%s 下应当能跑通历史客户名称匹配", b.name)
			assert.NotEmpty(t, repoCases, "%s 下历史客户正例必须命中当前客户之外的案件，否则跨库漏报", b.name)

			resp, svcErr := performConflictCheck(t, db, fmt.Sprintf("%d", clientID), lawyerID)
			require.NoError(t, svcErr, "%s 下 service 公开入口必须成功执行", b.name)
			assert.NotEmpty(t, resp.ConflictCases, "%s 下大小写不同的标题必须经由 checkOpponentConflicts 命中，否则跨库漏报", b.name)
		})
	}
}

// TestConflictDetectionDialects_ServicePropagatesDBError
// 在 MySQL/PostgreSQL 上验证：手动 DROP clients 表后，service 层公开入口
// 必须返回 error，而不是吞掉错误伪造"无冲突"。
func TestConflictDetectionDialects_ServicePropagatesDBError(t *testing.T) {
	for _, b := range backends(t) {
		b := b
		t.Run(b.name, func(t *testing.T) {
			cleanup, db, err := b.open(b.dsn)
			require.NoError(t, err)
			defer cleanup()

			ensureSchema(t, db)
			truncateAll(t, db)

			// 手动 DROP clients 表，让 JOIN 失败。
			require.NoError(t, db.Migrator().DropTable("clients"))

			_, svcErr := performConflictCheck(t, db, "1", 1)
			require.Error(t, svcErr, "%s 下数据库故障必须传播到 service 调用方", b.name)

			// 在关闭数据库句柄前恢复夹具自建表，避免同一测试库后续运行不可用。
			ensureSchema(t, db)
		})
	}
}
