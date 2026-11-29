package repositories

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"law-oa-go/internal/models"
)

// The historical query_builder fuzz targets lived in query_builder_test.go,
// which carried a "go:build ignore" tag and never compiled: their fuzz bodies
// iterated empty corpora without calling the production QueryBuilder. This
// file re-hosts the same target names as real, compiling fuzz entries over
// synthetic functional data. Each fuzz target owns an isolated in-memory
// database with its connection pool capped to 1 (which keeps the :memory:
// schema alive for every callback in the process) and closes it via f.Cleanup;
// no state is shared with other tests in the package.

func newSyntheticQueryDB(tb testing.TB) *gorm.DB {
	tb.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=private"), &gorm.Config{})
	require.NoError(tb, err)
	sqlDB, err := db.DB()
	require.NoError(tb, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(tb, db.AutoMigrate(&models.User{}))
	now := time.Now()
	users := []models.User{
		{Username: "qb-a", Name: "用户A", Email: "qb-a@example.com", Password: "password", Role: "user", Status: "active", CreatedAt: now, UpdatedAt: now},
		{Username: "qb-b", Name: "用户B", Email: "qb-b@example.com", Password: "password", Role: "user", Status: "active", CreatedAt: now, UpdatedAt: now},
		{Username: "qb-c", Name: "用户C", Email: "qb-c@example.com", Password: "password", Role: "user", Status: "active", CreatedAt: now, UpdatedAt: now},
	}
	require.NoError(tb, db.Create(&users).Error)
	tb.Cleanup(func() {
		sqlDB.Close()
	})
	return db
}

// queryBuilderWhereSemantics builds the production QueryBuilder twice over
// synthetic users: a dry-run instance for the WHERE text and bound variable,
// then a real instance to prove the condition filters rows in the database.
func queryBuilderWhereSemantics(t testing.TB, db *gorm.DB, condition, arg string) {
	dry := NewQueryBuilder[models.User](db.Session(&gorm.Session{DryRun: true})).Where(condition, arg).query.Find(&[]*models.User{})
	require.NoError(t, dry.Error)
	assert.Contains(t, dry.Statement.SQL.String(), condition)
	assert.Contains(t, dry.Statement.Vars, arg)

	real := NewQueryBuilder[models.User](db).Where(condition, arg)
	var rows []*models.User
	require.NoError(t, real.query.Find(&rows).Error)
	require.NotEmpty(t, rows, "condition %q with %q should match seeded users", condition, arg)
}

// queryBuilderLikeOrderSemantics builds WhereLike + Order on a dry-run session
// and asserts the LIKE binding and the ORDER BY direction in the statement,
// then executes really to prove the query runs against the seeded database.
func queryBuilderLikeOrderSemantics(t testing.TB, db *gorm.DB, column, pattern, direction string) {
	dry := NewQueryBuilder[models.User](db.Session(&gorm.Session{DryRun: true})).WhereLike(column, pattern).Order("name " + direction).query.Find(&[]*models.User{})
	require.NoError(t, dry.Error)
	assert.Contains(t, dry.Statement.SQL.String(), column+" LIKE ?")
	assert.Contains(t, dry.Statement.SQL.String(), "ORDER BY name "+direction)
	assert.Contains(t, dry.Statement.Vars, pattern)

	real := NewQueryBuilder[models.User](db).WhereLike(column, pattern).Order("name " + direction)
	var rows []*models.User
	require.NoError(t, real.query.Find(&rows).Error)
	require.NotEmpty(t, rows, "LIKE %q should match seeded users", pattern)
}

func Fuzz_QueryBuilder_Where(f *testing.F) {
	db := newSyntheticQueryDB(f)
	f.Add("name = ?", "用户A")
	f.Add("status = ?", "active")
	f.Add("role = ?", "user")
	f.Fuzz(func(t *testing.T, condition, arg string) {
		allowed := map[string]bool{"name = ?": true, "status = ?": true, "role = ?": true}
		if !allowed[condition] {
			t.Skip()
		}
		queryBuilderWhereSemantics(t, db, condition, arg)
	})
}

func Fuzz_QueryBuilder_Like(f *testing.F) {
	db := newSyntheticQueryDB(f)
	f.Add("name", "%用户%")
	f.Add("status", "act%")
	f.Add("role", "us%")
	f.Fuzz(func(t *testing.T, column, pattern string) {
		allowed := map[string]bool{"name": true, "status": true, "role": true}
		if !allowed[column] {
			t.Skip()
		}
		queryBuilderLikeOrderSemantics(t, db, column, pattern, "ASC")
	})
}

// Fuzz_QueryBuilder_Order pins a controlled column name and ASC/DESC keywords,
// asserts the ORDER BY clause in the dry-run statement, and asserts the real
// row order of the seeded users after execution.
func Fuzz_QueryBuilder_Order(f *testing.F) {
	db := newSyntheticQueryDB(f)
	f.Add("name", "ASC")
	f.Add("name", "DESC")
	f.Fuzz(func(t *testing.T, column, direction string) {
		if column != "name" || (direction != "ASC" && direction != "DESC") {
			t.Skip()
		}
		dry := NewQueryBuilder[models.User](db.Session(&gorm.Session{DryRun: true})).Order("name " + direction).query.Find(&[]*models.User{})
		require.NoError(t, dry.Error)
		assert.Contains(t, dry.Statement.SQL.String(), "ORDER BY name "+direction)

		real := NewQueryBuilder[models.User](db).Order("name " + direction)
		var rows []*models.User
		require.NoError(t, real.query.Find(&rows).Error)
		require.Len(t, rows, 3)
		if direction == "ASC" {
			require.Equal(t, "用户A", rows[0].Name)
			require.Equal(t, "用户C", rows[2].Name)
		} else {
			require.Equal(t, "用户C", rows[0].Name)
			require.Equal(t, "用户A", rows[2].Name)
		}
	})
}
