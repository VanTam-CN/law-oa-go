package handlers

// 同秒并发建案的 intake_code 唯一约束回归。
//
// 历史首红保留（生成器单测记录 61e2fec，head=61bcc9f overlay=a9a5116）：
// guards.tests.TestGenerateIntakeCodeSameSecondDistinct = "fail"，
// guards.first_repeated_generation = 24121 —— 32 位熵（4 字节 / 8 hex）后缀在
// 100000 次同秒生成的生日碰撞区间内首次撞号。本版本把随机后缀加倍到 8 字节
// （64 位熵 / 16 hex），原 100000 次断言强度不变（下方
// TestGenerateIntakeCodeSameSecondDistinct），既不删除也不放宽。
//
// 修复后编码带毫秒与 crypto/rand 后缀，插入侧对 intake_code 唯一约束冲突换号
// 有限次重试。本文件用确定性生成器注入 + SQLite 唯一索引夹具钉住：
// 碰撞→换号→成功、非 intake_code 冲突不重试、重试上限有界。

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	gin "github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/driver/sqlite"
	gorm "gorm.io/gorm"
)

func newIntakeCodeCollisionDB(t *testing.T) (*DemoAggregateHandler, *gorm.DB) {
	t.Helper()
	t.Setenv("SUBJECT_DATA_KEY", strings.Repeat("r", 32))
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	ddl := []string{
		// intake_code 带唯一约束，模拟 bootstrap idx_case_intakes_intake_code /
		// demo 迁移 case_intakes_intake_code_key 两种建库路径的共同行为。
		"CREATE TABLE case_intakes (id TEXT PRIMARY KEY, intake_code TEXT NOT NULL UNIQUE, title TEXT, case_type TEXT, description TEXT, priority TEXT, client_id INTEGER, created_by TEXT, status TEXT, metadata TEXT, created_at DATETIME, updated_at DATETIME)",
		"CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, role TEXT, status TEXT, department TEXT, deleted_at DATETIME)",
	}
	for _, stmt := range ddl {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("create table: %v", err)
		}
	}
	legacyCode := "INT-20261125153045"
	if err := db.Exec(
		"INSERT INTO case_intakes (id, intake_code, title, status, metadata) VALUES ('legacy-intake', ?, '遗留同秒编号行', 'draft', '{}')",
		legacyCode,
	).Error; err != nil {
		t.Fatalf("seed legacy intake row: %v", err)
	}
	return NewDemoAggregateHandler(db), db
}

func newIntakeCodeRouter(h *DemoAggregateHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", c.GetHeader("X-Test-Role"))
		c.Set("user_id", c.GetHeader("X-Test-User-Id"))
		c.Next()
	})
	r.POST("/api/v1/case-intakes", h.CreateCaseIntake)
	return r
}

func intakeCodePost(t *testing.T, r *gin.Engine, body string) (int, map[string]interface{}) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/case-intakes", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-Role", "lawyer")
	req.Header.Set("X-Test-User-Id", "7")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var payload map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &payload)
	return w.Code, payload
}

func intakeCodeFromResponse(t *testing.T, payload map[string]interface{}) string {
	t.Helper()
	data, _ := payload["data"].(map[string]interface{})
	code, _ := data["intake_code"].(string)
	return code
}

// 新编码保持 INT-<14位秒级> 既有可读前缀，毫秒+16位hex 后缀，不超 VARCHAR(50)。
func TestGenerateIntakeCodeKeepsLegacyPrefixShape(t *testing.T) {
	now := time.Date(2026, 11, 25, 15, 30, 45, 123_000_000, time.Local)
	code := generateIntakeCode(now)
	if want := "INT-20261125153045"; !strings.HasPrefix(code, want) {
		t.Fatalf("秒级前缀必须与旧格式兼容: got %q want prefix %q", code, want)
	}
	shape := regexp.MustCompile(`^INT-\d{14}\d{3}-[0-9a-f]{16}$`)
	if !shape.MatchString(code) {
		t.Fatalf("编码形态必须为 INT-<14秒><3毫秒>-<16hex>: %q", code)
	}
	if len(code) > 50 {
		t.Fatalf("编码超出 intake_code VARCHAR(50): %d", len(code))
	}
}

// 编码总长钉死为 38（INT- 4 + 秒 14 + 毫秒 3 + 分隔符 1 + 后缀 16）。
func TestGenerateIntakeCodeLength38(t *testing.T) {
	now := time.Now()
	for i := 0; i < 100; i++ {
		code := generateIntakeCode(now)
		if got := len(code); got != 38 {
			t.Fatalf("编码总长应为 38, got %d (%q)", got, code)
		}
	}
}

// 同一秒内持续生成必须两两互异（历史首红：32 位熵在第 24121 次撞号；
// 本断言保持 100000 次强度，验证 64 位熵通过）。
func TestGenerateIntakeCodeSameSecondDistinct(t *testing.T) {
	now := time.Now()
	seen := make(map[string]struct{}, 100000)
	for i := 0; i < 100000; i++ {
		code := generateIntakeCode(now)
		if _, clash := seen[code]; clash {
			t.Fatalf("同秒第 %d 次生成出现重复编码 %s", i+1, code)
		}
		seen[code] = struct{}{}
	}
}

// 首选编码与遗留行同值触发唯一约束：必须换号重跑事务并成功，且遗留行原样保留。
func TestCreateCaseIntakeRegeneratesCodeOnIntakeCodeConflict(t *testing.T) {
	h, db := newIntakeCodeCollisionDB(t)
	legacyCode := "INT-20261125153045"
	calls := 0
	h.intakeCodeFn = func(time.Time) string {
		calls++
		if calls == 1 {
			return legacyCode // 与遗留行同值，必然触发唯一约束
		}
		return fmt.Sprintf("INT-20261125153045123-rr%02d%012x", calls-1, calls)
	}

	code, payload := intakeCodePost(t, newIntakeCodeRouter(h), `{"title":"碰撞换号回归"}`)
	if code != http.StatusCreated {
		t.Fatalf("碰撞后换号重试必须成功创建, got status=%d payload=%v", code, payload)
	}
	generated := intakeCodeFromResponse(t, payload)
	want := fmt.Sprintf("INT-20261125153045123-rr%02d%012x", 1, 2)
	if generated != want {
		t.Fatalf("换号后应返回第二次生成的编码 %s, got %s", want, generated)
	}
	if calls != 2 {
		t.Fatalf("生成器应恰好调用 2 次（首选+换号一次）, got %d", calls)
	}
	var count int64
	if err := db.Table("case_intakes").Count(&count).Error; err != nil {
		t.Fatalf("reload intakes: %v", err)
	}
	if count != 2 {
		t.Fatalf("遗留行必须保留且新行恰好一条, got %d rows", count)
	}
	var newCode string
	if err := db.Table("case_intakes").Select("intake_code").Where("id <> 'legacy-intake'").Take(&newCode).Error; err != nil {
		t.Fatalf("reload new intake: %v", err)
	}
	if newCode != generated {
		t.Fatalf("落库编码应与响应一致: %s vs %s", newCode, generated)
	}
}

// 非 intake_code 的重复键（如 case_intake_parties 的触发器强制冲突）不得触发
// 换号重试，避免掩盖真实错误。
func TestCreateCaseIntakeDoesNotRetryForeignDuplicateKey(t *testing.T) {
	h, db := newIntakeCodeCollisionDB(t)
	if err := db.Exec("CREATE TRIGGER force_foreign_duplicate BEFORE INSERT ON case_intakes WHEN NEW.title = '强制外部重复键' BEGIN SELECT RAISE(ABORT, 'UNIQUE constraint failed: case_intake_parties.intake_id'); END").Error; err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	calls := 0
	h.intakeCodeFn = func(time.Time) string {
		calls++
		return "INT-20261125153045123-foreign0000000000000000"
	}

	code, _ := intakeCodePost(t, newIntakeCodeRouter(h), `{"title":"强制外部重复键"}`)
	if code != http.StatusInternalServerError {
		t.Fatalf("非 intake_code 冲突必须原样 500, got status=%d", code)
	}
	if calls != 1 {
		t.Fatalf("外部重复键不得重试, 生成器应恰好调用 1 次, got %d", calls)
	}
	var count int64
	if err := db.Table("case_intakes").Count(&count).Error; err != nil {
		t.Fatalf("reload intakes: %v", err)
	}
	if count != 1 {
		t.Fatalf("失败写入不得落库（遗留行除外应为 0 行）, got %d", count-1)
	}
}

// 即使换号仍持续碰撞，也必须在有限次后停止并把错误上抛（不允许无限重试）。
func TestCreateCaseIntakeStopsRetryingAfterBoundedAttempts(t *testing.T) {
	h, db := newIntakeCodeCollisionDB(t)
	legacyCode := "INT-20261125153045"
	calls := 0
	h.intakeCodeFn = func(time.Time) string {
		calls++
		return legacyCode // 永远与遗留行同值
	}

	code, _ := intakeCodePost(t, newIntakeCodeRouter(h), `{"title":"重试上限回归"}`)
	if code != http.StatusInternalServerError {
		t.Fatalf("重试耗尽后必须 500, got status=%d", code)
	}
	if calls != 1+intakeCodeMaxSuffixRetries {
		t.Fatalf("生成器应调用 1+重试上限 次, got %d", calls)
	}
	var count int64
	if err := db.Table("case_intakes").Count(&count).Error; err != nil {
		t.Fatalf("reload intakes: %v", err)
	}
	if count != 1 {
		t.Fatalf("全部失败后只允许遗留行, got %d rows", count)
	}
}

// PG 路径：errors.As 到 pgconn.PgError 后按 SQLSTATE 23505 且约束名精确匹配才
// 可重试；23505 但约束名不同、其他 SQLSTATE 均不得判定为换号场景（假阳性防护）。
func TestIsIntakeCodeDuplicateKeyErrorPgPrecision(t *testing.T) {
	positives := []string{"idx_case_intakes_intake_code", "case_intakes_intake_code_key"}
	for _, cn := range positives {
		pgErr := &pgconn.PgError{Code: "23505", ConstraintName: cn, Detail: "Key (intake_code)=(INT-x) already exists."}
		if !isIntakeCodeDuplicateKeyError(fmt.Errorf("insert failed: %w", pgErr)) {
			t.Fatalf("约束 %s 必须判定为可换号重试", cn)
		}
	}
	negatives := []*pgconn.PgError{
		{Code: "23505", ConstraintName: "case_intakes_pkey"},
		{Code: "23505", ConstraintName: "case_intakes_intake_code_key", TableName: "case_materials"},
		{Code: "23505", ConstraintName: "idx_case_intake_parties_intake_id"},
		{Code: "23503", ConstraintName: "idx_case_intakes_intake_code"},
		{Code: "42P01", ConstraintName: "idx_case_intakes_intake_code"},
	}
	for _, pgErr := range negatives {
		if isIntakeCodeDuplicateKeyError(pgErr) {
			t.Fatalf("约束 %s/%s 不得判定为可换号重试", pgErr.Code, pgErr.ConstraintName)
		}
	}
	wrapped := fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505", ConstraintName: "users_email_key", Message: "intake_code mentioned", Detail: "Key (intake_code) already exists."})
	if isIntakeCodeDuplicateKeyError(wrapped) {
		t.Fatal("文本含 intake_code 但约束名不匹配不得重试")
	}
}

func TestIsIntakeCodeDuplicateKeyErrorOtherDrivers(t *testing.T) {
	for _, tc := range []struct {
		err   error
		retry bool
	}{
		{errors.New("UNIQUE constraint failed: case_intakes.intake_code"), true},
		{errors.New("UNIQUE constraint failed: case_intakes.intake_code_archive"), false},
		{errors.New("UNIQUE constraint failed: case_materials.intake_id"), false},
		{&mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'x' for key 'case_intakes.idx_case_intakes_intake_code'"}, true},
		{&mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'x' for key 'intake_code'"}, true},
		{&mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'intake_code' for key 'users.email'"}, false},
		{&mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'x' for key 'case_intakes.intake_code_archive'"}, false},
		{&mysql.MySQLError{Number: 1452, Message: "foreign key error for key 'intake_code'"}, false},
	} {
		if got := isIntakeCodeDuplicateKeyError(tc.err); got != tc.retry {
			t.Errorf("%v: retry=%v, want %v", tc.err, got, tc.retry)
		}
	}
}
