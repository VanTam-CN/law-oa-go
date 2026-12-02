#!/bin/bash
set -euo pipefail
w=$1; location=$2; label=$3; cd "$location"
umask 077
export GOTOOLCHAIN=go1.25.14 DB_HOST=127.0.0.1 DB_PORT=18790 DB_DRIVER=postgres DB_SSLMODE=disable DB_DATABASE=np_first_slice_dev DB_USERNAME=np_m1
DB_PASSWORD=$(openssl rand -hex 24); JWT_SECRET=$(openssl rand -hex 32); NP_FIXTURE_PASSWORD=$(openssl rand -hex 20)
export DB_PASSWORD JWT_SECRET NP_FIXTURE_PASSWORD POSTGRES_USER=$DB_USERNAME POSTGRES_DB=$DB_DATABASE POSTGRES_PASSWORD=$DB_PASSWORD PGPASSWORD=$DB_PASSWORD ONLYOFFICE_ENABLED=false
unset PGHOSTADDR PGSERVICE PGOPTIONS
p=${NP86_PSQL:-$(command -v psql || echo /usr/local/opt/libpq/bin/psql)}
q(){ "$p" -XAtq -v ON_ERROR_STOP=1 -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USERNAME" -d "$1" -c "$2"; }
export NP86_PSQL=$p
go build -mod=readonly -o "$w/$label-migrate" ./cmd/migrate
cid=$(docker run --rm -d --tmpfs /var/lib/postgresql/data -p 127.0.0.1:18790:5432 -e POSTGRES_USER -e POSTGRES_DB -e POSTGRES_PASSWORD postgres:16.14)
trap 'docker rm -f "$cid" >/dev/null' EXIT
for ((i=0;i<40;i++)); do q "$DB_DATABASE" 'select 1' >/dev/null 2>&1 && break; sleep 1; done
test "$(q "$DB_DATABASE" "select current_database()||':'||current_user||':'||current_setting('server_version_num')")" = np_first_slice_dev:np_m1:160014
"$w/$label-migrate" -command bootstrap
"$w/$label-migrate" -command bootstrap
bash scripts/np-first-slice/apply-main-np86.sh
/usr/bin/python3 - "$w" "$location" "$label" <<'PY'
import json,sys,pathlib
w,src=map(pathlib.Path,sys.argv[1:3]);(w/(sys.argv[3]+'-overlay.json')).write_text(json.dumps({'Replace':{str(src/'internal/router/deps_ephemeral_test.go'):str(w/'probe.go'),str((src/'internal/router/deps_ephemeral_test.go').resolve()):str((w/'probe.go').resolve())}}))
PY
go test -mod=readonly -count=1 -overlay="$w/$label-overlay.json" -run '^TestDependencyCandidatePG$' -v ./internal/router > "$w/$label-pg-router.log" 2>&1
grep 'PG_AUTH_OK' "$w/$label-pg-router.log" >/dev/null
q "$DB_DATABASE" 'CREATE DATABASE dep_history'
mkdir -p "$w/$label-migrations"; cp migrations/000078_auth_token_sessions.*.sql migrations/000079_production_external_evidence.*.sql "$w/$label-migrations/"
export DB_DATABASE=dep_history
printf '%s\n' 'CREATE TABLE dep_sentinel(n bigint PRIMARY KEY); INSERT INTO dep_sentinel VALUES(41);' > "$w/$label-migrations/000001_fixture.up.sql"
printf '%s\n' 'DROP TABLE dep_sentinel;' > "$w/$label-migrations/000001_fixture.down.sql"
q "$DB_DATABASE" "BEGIN; $(cat "$w/$label-migrations/000001_fixture.up.sql") CREATE TABLE schema_migrations(version bigint PRIMARY KEY,dirty boolean NOT NULL); INSERT INTO schema_migrations VALUES (1,false); COMMIT"
m(){ "$w/$label-migrate" -migrations "$w/$label-migrations" "$@"; }
m -command steps -steps=1
test "$(q "$DB_DATABASE" 'SELECT version::text||dirty::text FROM schema_migrations')" = 78false
q "$DB_DATABASE" "INSERT INTO auth_token_sessions(id,user_id,access_token_uuid,refresh_token_uuid,access_token_expires,refresh_token_expires) VALUES('fixture',1,'access','refresh',now(),now())"
docker exec "$cid" pg_dump -U np_m1 -Fc dep_history > "$w/$label.dump"
mkdir -p "$w/$label-end-of-history"
cp "$w/$label-migrations"/000001* "$w/$label-migrations"/000078* "$w/$label-end-of-history/"
if "$w/$label-migrate" -migrations "$w/$label-end-of-history" -command steps -steps=-1 > "$w/$label-no-pending.log" 2>&1; then
  echo "unexpected rollback at end of history"; exit 1
fi
grep -Fq 'contains no SQL migration files' "$w/$label-no-pending.log"
test "$(q "$DB_DATABASE" 'SELECT version::text||dirty::text FROM schema_migrations')" = 78false
test "$(q "$DB_DATABASE" 'SELECT id FROM auth_token_sessions')" = fixture
echo PG_END_OF_HISTORY_REFUSAL_CONFIRMED
m -command steps -steps=-1
test "$(q "$DB_DATABASE" "SELECT to_regclass('auth_token_sessions') IS NULL")" = t
test "$(q "$DB_DATABASE" 'SELECT n FROM dep_sentinel')" = 41
test "$(q "$DB_DATABASE" 'SELECT version::text||dirty::text FROM schema_migrations')" = 1false
q "$DB_DATABASE" 'CREATE DATABASE dep_restored'
docker exec -i "$cid" pg_restore -U np_m1 -d dep_restored --exit-on-error < "$w/$label.dump"
test "$(q dep_restored "SELECT string_agg(id,',') FROM auth_token_sessions")" = fixture
test "$(q dep_restored 'SELECT n FROM dep_sentinel')" = 41
test "$(q dep_restored 'SELECT version::text||dirty::text FROM schema_migrations')" = 78false
echo PG_MIGRATION_OK
