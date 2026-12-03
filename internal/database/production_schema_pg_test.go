package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"regexp"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestProductionSchemaBootstrapPG(t *testing.T) {
	if os.Getenv("LAW_OA_RUN_SCHEMA_BOOTSTRAP_PG") != "1" || os.Getenv("LAW_OA_SCHEMA_BOOTSTRAP_PG_DSN") == "" {
		t.Skip("requires a disposable PostgreSQL 16.14 database and LAW_OA_RUN_SCHEMA_BOOTSTRAP_PG=1")
	}

	ctx := context.Background()
	dsn := os.Getenv("LAW_OA_SCHEMA_BOOTSTRAP_PG_DSN")
	raw, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open PostgreSQL test database: %v", err)
	}
	defer raw.Close()
	var databaseName, username, serverVersion string
	if err := raw.QueryRowContext(ctx, `SELECT current_database(), current_user, current_setting('server_version_num')`).Scan(&databaseName, &username, &serverVersion); err != nil {
		t.Fatalf("read PostgreSQL identity: %v", err)
	}
	if serverVersion != "160014" || username != "np69_owner" || !regexp.MustCompile(`^np69_schema_[a-z0-9]+$`).MatchString(databaseName) {
		t.Fatalf("refusing non-fixture database %s:%s:%s", databaseName, username, serverVersion)
	}
	var publicTableCount int
	if err := raw.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p','v','m','f')`).Scan(&publicTableCount); err != nil {
		t.Fatalf("inspect public schema: %v", err)
	}
	if publicTableCount != 0 {
		t.Fatalf("fixture public schema must be empty, found %d relations", publicTableCount)
	}

	publicDB, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open GORM connection: %v", err)
	}
	t.Run("default public schema", func(t *testing.T) {
		assertLegalSchemaBootstrap(t, publicDB, raw, "public")
	})

	t.Run("new schema before populated search path fallback", func(t *testing.T) {
		var suffix string
		if err := raw.QueryRowContext(ctx, `SELECT substr(md5(random()::text), 1, 8)`).Scan(&suffix); err != nil {
			t.Fatalf("generate fixture schema names: %v", err)
		}
		target, fallback := "np69_target_"+suffix, "np69_fallback_"+suffix
		if _, err := raw.ExecContext(ctx, `CREATE SCHEMA "`+target+`"`); err != nil {
			t.Fatalf("create target schema: %v", err)
		}
		if _, err := raw.ExecContext(ctx, `CREATE SCHEMA "`+fallback+`"`); err != nil {
			t.Fatalf("create fallback schema: %v", err)
		}
		t.Cleanup(func() {
			_, _ = raw.ExecContext(ctx, `DROP SCHEMA IF EXISTS "`+target+`" CASCADE`)
			_, _ = raw.ExecContext(ctx, `DROP SCHEMA IF EXISTS "`+fallback+`" CASCADE`)
		})
		if _, err := raw.ExecContext(ctx, `CREATE TABLE "`+fallback+`".legal_categories (id integer PRIMARY KEY)`); err != nil {
			t.Fatalf("create fallback shadow table: %v", err)
		}

		conn, err := raw.Conn(ctx)
		if err != nil {
			t.Fatalf("acquire schema-scoped connection: %v", err)
		}
		if _, err := conn.ExecContext(ctx, `SET search_path TO "`+target+`", "`+fallback+`", public`); err != nil {
			_ = conn.Close()
			t.Fatalf("set multi-schema search_path: %v", err)
		}
		schemaDB, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{})
		if err != nil {
			_ = conn.Close()
			t.Fatalf("open schema-scoped GORM connection: %v", err)
		}
		assertLegalSchemaBootstrap(t, schemaDB, conn, target)
		if err := conn.Close(); err != nil {
			t.Errorf("close schema-scoped connection: %v", err)
		}
	})
}

type schemaQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func assertLegalSchemaBootstrap(t *testing.T, db *gorm.DB, conn schemaQueryer, schema string) {
	t.Helper()
	if err := BootstrapProductionSchema(db); err != nil {
		t.Fatalf("bootstrap schema %s: %v", schema, err)
	}
	assertLegalCategoryContract(t, conn, schema)
	var before string
	if err := conn.QueryRowContext(context.Background(), `SELECT md5((SELECT string_agg(indexname || ':' || indexdef, ',' ORDER BY indexname) FROM pg_indexes WHERE schemaname=$1) || (SELECT string_agg(conname || ':' || pg_get_constraintdef(oid), ',' ORDER BY conname) FROM pg_constraint c JOIN pg_class r ON r.oid=c.conrelid JOIN pg_namespace n ON n.oid=r.relnamespace WHERE n.nspname=$1) || (SELECT string_agg(tablename, ',' ORDER BY tablename) FROM pg_tables WHERE schemaname=$1))`, schema).Scan(&before); err != nil {
		t.Fatalf("snapshot schema contract before idempotency pass: %v", err)
	}
	if err := BootstrapProductionSchema(db); err != nil {
		t.Fatalf("repeat bootstrap schema %s: %v", schema, err)
	}
	var after string
	if err := conn.QueryRowContext(context.Background(), `SELECT md5((SELECT string_agg(indexname || ':' || indexdef, ',' ORDER BY indexname) FROM pg_indexes WHERE schemaname=$1) || (SELECT string_agg(conname || ':' || pg_get_constraintdef(oid), ',' ORDER BY conname) FROM pg_constraint c JOIN pg_class r ON r.oid=c.conrelid JOIN pg_namespace n ON n.oid=r.relnamespace WHERE n.nspname=$1) || (SELECT string_agg(tablename, ',' ORDER BY tablename) FROM pg_tables WHERE schemaname=$1))`, schema).Scan(&after); err != nil {
		t.Fatalf("snapshot schema contract after idempotency pass: %v", err)
	}
	if before != after {
		t.Fatalf("repeat bootstrap changed indexes, constraints, or tables in %s", schema)
	}
}

func assertLegalCategoryContract(t *testing.T, conn schemaQueryer, schema string) {
	t.Helper()
	var count int
	if err := conn.QueryRowContext(context.Background(), `SELECT count(*) FROM pg_tables WHERE schemaname=$1 AND tablename IN ('legal_categories','legal_statutes')`, schema).Scan(&count); err != nil {
		t.Fatalf("inspect legal tables in %s: %v", schema, err)
	}
	if count != 2 {
		t.Fatalf("expected legal tables in %s, found %d", schema, count)
	}
	var uniqueIndexes int
	if err := conn.QueryRowContext(context.Background(), `SELECT count(*) FROM pg_indexes WHERE schemaname=$1 AND tablename='legal_categories' AND indexdef LIKE 'CREATE UNIQUE INDEX%'`, schema).Scan(&uniqueIndexes); err != nil {
		t.Fatalf("inspect legal category unique indexes in %s: %v", schema, err)
	}
	if uniqueIndexes != 2 {
		t.Fatalf("expected two legal category unique indexes in %s, found %d", schema, uniqueIndexes)
	}
	var categoryForeignKey bool
	if err := conn.QueryRowContext(context.Background(), `SELECT EXISTS (SELECT 1 FROM pg_constraint c JOIN pg_class src ON src.oid=c.conrelid JOIN pg_namespace src_ns ON src_ns.oid=src.relnamespace JOIN pg_class dst ON dst.oid=c.confrelid JOIN pg_namespace dst_ns ON dst_ns.oid=dst.relnamespace WHERE c.contype='f' AND src.relname='legal_statutes' AND dst.relname='legal_categories' AND src_ns.nspname=$1 AND dst_ns.nspname=$1 AND pg_get_constraintdef(c.oid) LIKE '%category_id%')`, schema).Scan(&categoryForeignKey); err != nil {
		t.Fatalf("inspect legal statute category foreign key in %s: %v", schema, err)
	}
	if !categoryForeignKey {
		t.Fatalf("legal_statutes.category_id must reference %s.legal_categories", schema)
	}
	var version string
	if err := conn.QueryRowContext(context.Background(), `SELECT version FROM `+fmt.Sprintf(`"%s".schema_bootstrap_state WHERE id=1`, schema)).Scan(&version); err != nil {
		t.Fatalf("read schema bootstrap version in %s: %v", schema, err)
	}
	if version != ProductionSchemaVersion {
		t.Fatalf("schema version changed: got %q, want %q", version, ProductionSchemaVersion)
	}
}
