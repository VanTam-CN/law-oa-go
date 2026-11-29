// Copyright (c) 2026 Law OA Go Project
// Licensed under MIT

package repositories

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	gorm "gorm.io/gorm"

	"law-oa-go/internal/models"
)

// The historical query_builder fuzz targets lived in query_builder_test.go,
// which carried a "go:build ignore" tag and never compiled: their fuzz bodies
// iterated empty corpora without calling the production QueryBuilder. This
// file re-hosts the same target names as real, compiling fuzz entries over
// synthetic functional data. Each fuzz target owns an isolated in-memory
// database with its connection pool capped to 1 (which keeps the :memory:
// schema alive for every callback in the process) and closes it via a
// Cleanup registered before any seeding work; no state is shared with other
// tests in the package.

func newSyntheticQueryDB(tb testing.TB) *gorm.DB {
	tb.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=private"), &gorm.Config{})
	require.NoError(tb, err)
	sqlDB, err := db.DB()
	require.NoError(tb, err)
	tb.Cleanup(func() {
		if closeErr := sqlDB.Close(); closeErr != nil {
			tb.Errorf("close in-memory sqlite: %v", closeErr)
		}
	})
	sqlDB.SetMaxOpenConns(1)
	require.NoError(tb, db.AutoMigrate(&models.User{}))
	now := time.Now()
	users := []models.User{
		{Username: "qb-a", Name: "用户A", Email: "qb-a@example.com", Password: "password", Role: "user", Status: "active", CreatedAt: now, UpdatedAt: now},
		{Username: "qb-b", Name: "用户B", Email: "qb-b@example.com", Password: "password", Role: "user", Status: "active", CreatedAt: now, UpdatedAt: now},
		{Username: "qb-c", Name: "用户C", Email: "qb-c@example.com", Password: "password", Role: "user", Status: "active", CreatedAt: now, UpdatedAt: now},
	}
	require.NoError(tb, db.Create(&users).Error)
	return db
}

func userIDs(rows []*models.User) []uint {
	ids := make([]uint, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}

// queryBuilderWhereSemantics expects the same row IDs as a direct parameter
// query over the same fixture; equality also covers inputs that legitimately
// match zero rows, so an empty result is a valid outcome rather than an error.
func queryBuilderWhereSemantics(t *testing.T, db *gorm.DB, condition, arg string) {
	var want []*models.User
	require.NoError(t, db.Where(condition, arg).Find(&want).Error)

	builder := NewQueryBuilder[models.User](db).Where(condition, arg)
	var got []*models.User
	require.NoError(t, builder.query.Find(&got).Error)
	require.Equal(t, userIDs(want), userIDs(got),
		"QueryBuilder Where(%q, %q) diverged from the direct query", condition, arg)
}

// queryBuilderLikeOrderSemantics expects the same ordered row IDs as a direct
// parameterized LIKE + ORDER BY query over the same fixture; equality covers
// hit and zero-hit patterns alike.
func queryBuilderLikeOrderSemantics(t *testing.T, db *gorm.DB, column, pattern, direction string) {
	var want []*models.User
	require.NoError(t, db.Where(column+" LIKE ?", pattern).Order("name "+direction).Find(&want).Error)

	builder := NewQueryBuilder[models.User](db).WhereLike(column, pattern).Order("name " + direction)
	var got []*models.User
	require.NoError(t, builder.query.Find(&got).Error)
	require.Equal(t, userIDs(want), userIDs(got),
		"QueryBuilder WhereLike(%q, %q) + Order(%q) diverged from the direct query", column, pattern, direction)
}

func Fuzz_QueryBuilder_Where(f *testing.F) {
	db := newSyntheticQueryDB(f)
	f.Add("name = ?", "用户A")
	f.Add("name = ?", "不存在")
	f.Add("status = ?", "active")
	f.Add("role = ?", "user")
	f.Add("role = ?", "admin")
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
	f.Add("name", "%不存在%")
	f.Add("status", "act%")
	f.Add("status", "zz%")
	f.Add("role", "us%")
	f.Add("role", "ad%")
	f.Fuzz(func(t *testing.T, column, pattern string) {
		allowed := map[string]bool{"name": true, "status": true, "role": true}
		if !allowed[column] {
			t.Skip()
		}
		queryBuilderLikeOrderSemantics(t, db, column, pattern, "ASC")
	})
}

// Fuzz_QueryBuilder_Order pins a controlled column name and ASC/DESC keywords,
// and expects the production Order chain to produce the identical ordered row
// IDs as the same direct query over the fixture.
func Fuzz_QueryBuilder_Order(f *testing.F) {
	db := newSyntheticQueryDB(f)
	f.Add("name", "ASC")
	f.Add("name", "DESC")
	f.Fuzz(func(t *testing.T, column, direction string) {
		if column != "name" || (direction != "ASC" && direction != "DESC") {
			t.Skip()
		}
		var want []*models.User
		require.NoError(t, db.Order("name "+direction).Find(&want).Error)

		builder := NewQueryBuilder[models.User](db).Order("name " + direction)
		var got []*models.User
		require.NoError(t, builder.query.Find(&got).Error)
		require.Equal(t, userIDs(want), userIDs(got),
			"QueryBuilder Order(name %s) diverged from the direct query", direction)
	})
}
