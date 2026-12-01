#!/usr/bin/env bash
# Synthetic regression for fuzz evidence locatability.
# Drives scripts/fuzzing_test.sh in full mode with a stub `go`,
# collecting FUZZ_CI_EVENTS fd-3 events. No real fuzzing runs here.
# Public event contract: FUZZ_TARGET_START NAME /
# FUZZ_TARGET_FAIL NAME reason=go_test_nonzero|go_test_timeout|target_failed|missing_pass|log_write_failed exit=N.
# Success receipts come only from scripts/np-ci/check-fuzz-result.sh; events carry no PASS lines.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
SCRIPT="$ROOT/scripts/fuzzing_test.sh"
CHECK="$ROOT/scripts/np-ci/check-fuzz-result.sh"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

fail() { echo "REGRESSION_FAIL $1" >&2; exit 1; }

[[ -f "$SCRIPT" ]] || fail "fuzzing_test_missing"
[[ -f "$CHECK" ]] || fail "check_fuzz_result_missing"

mkdir -p "$TMP/bin"
cat > "$TMP/bin/go" <<'STUB'
#!/bin/bash
case "$1" in
version) echo 'go version go1.25.0 fixture' ;;
clean) exit "${CLEAN_RC:-0}" ;;
test)
  name=''
  for arg in "$@"; do
    case "$arg" in
      -fuzz=*) name="${arg#-fuzz=}" ;;
    esac
  done
  name="${name#^}"
  name="${name%?}"  # strip trailing $ anchor
  printf '%s\n' "$name" >>"$CALLS"
  if [[ "$name" == "$CHOSEN" ]]; then
    case "$MODE" in
      nonzero_after_pass)
        printf '%s\n' "--- PASS: $name (0.00s)"
        printf '%s\n' 'SYNTHETIC_RAW_ERROR_MARKER private-only' >&2
        exit 23 ;;
      missing_pass)
        printf '%s\n' "--- PASS: ${name}Other (0.00s)"
        exit 0 ;;
    esac
  fi
  printf '%s\n' "--- PASS: $name (0.00s)"
  echo PASS
  ;;
*) exit 95 ;;
esac
STUB
chmod +x "$TMP/bin/go"

targets=(Fuzz_JWTKeyManager_ValidateToken Fuzz_CaseValidator_Validate Fuzz_ClientValidator_Validate Fuzz_LawyerValidator_Validate Fuzz_QueryBuilder_Where Fuzz_QueryBuilder_Like Fuzz_QueryBuilder_Order Fuzz_CacheService_SetAndGet Fuzz_CacheService_SetWithExpiration Fuzz_CacheService_ConcurrentAccess Fuzz_LayeredCache_Get Fuzz_WorkerPool_SubmitTask Fuzz_CircuitBreaker_Execute Fuzz_RateLimiter_Allow Fuzz_ConcurrentService_SubmitTask)
[[ ${#targets[@]} == 15 ]] || fail "target_list_count"

run_case() {
  local name=$1 mode=$2 chosen=$3
  local out="$TMP/$name"
  mkdir -p "$out/results"
  if [[ "$mode" == "tee_fail" ]]; then
    # Force tee write failure for the chosen target only.
    mkdir "$out/results/fuzz-$chosen.log"
  fi
  local rc=0
  (
    export PATH="$TMP/bin:$PATH"
    export CLEAN_RC=${4:-0} FUZZ_CI_EVENTS=1 MODE="$mode" CHOSEN="$chosen" CALLS="$out/calls.txt"
    bash "$SCRIPT" -a -t 1s -f 1 -o "$out/results" 3>"$out/events.txt" >"$out/private.txt" 2>&1
  ) || rc=$?
  echo "$rc" >"$out/rc.txt"
}

write_starts() {
  local file=$1 count=$2 i
  : > "$file"
  for ((i = 0; i < count; i++)); do
    echo "FUZZ_TARGET_START ${targets[$i]}" >>"$file"
  done
}

run_case nonzero_case nonzero_after_pass Fuzz_QueryBuilder_Where
run_case missing_case missing_pass Fuzz_QueryBuilder_Where
run_case tee_case tee_fail Fuzz_QueryBuilder_Where
run_case green_case none NONE
run_case double_case nonzero_after_pass Fuzz_QueryBuilder_Where 19
run_case cleanup_case none NONE 19

write_starts "$TMP/exp-nonzero.txt" 5
echo "FUZZ_TARGET_FAIL Fuzz_QueryBuilder_Where reason=go_test_nonzero exit=23" >>"$TMP/exp-nonzero.txt"
write_starts "$TMP/exp-missing.txt" 5
echo "FUZZ_TARGET_FAIL Fuzz_QueryBuilder_Where reason=missing_pass exit=1" >>"$TMP/exp-missing.txt"
write_starts "$TMP/exp-tee.txt" 5
echo "FUZZ_TARGET_FAIL Fuzz_QueryBuilder_Where reason=log_write_failed exit=1" >>"$TMP/exp-tee.txt"
write_starts "$TMP/exp-green.txt" 15
for pair in 'nonzero double' 'green cleanup'; do
  read -r base name <<< "$pair"
  cp "$TMP/exp-$base.txt" "$TMP/exp-$name.txt"
  echo "FUZZ_RUN_FAIL reason=cleanup_failed exit=19" >>"$TMP/exp-$name.txt"
done

assert_case() {
  local name=$1 expfile=$2 expect_rc=$3 expect_calls=$4
  local out="$TMP/$name" rc calls
  rc=$(cat "$out/rc.txt")
  [[ "$rc" == "$expect_rc" ]] || fail "$name rc=$rc want=$expect_rc"
  diff "$out/events.txt" "$expfile" >/dev/null || fail "$name events_mismatch"
  calls=$(wc -l < "$out/calls.txt" | tr -d " ")
  [[ "$calls" == "$expect_calls" ]] || fail "$name go_calls=$calls want=$expect_calls"
  if grep -q "FUZZ_TARGET_PASS" "$out/events.txt"; then fail "$name pass_event_forbidden"; fi
}

assert_case nonzero_case "$TMP/exp-nonzero.txt" 23 5
assert_case missing_case "$TMP/exp-missing.txt" 1 5
assert_case tee_case "$TMP/exp-tee.txt" 1 5
assert_case green_case "$TMP/exp-green.txt" 0 15
assert_case double_case "$TMP/exp-double.txt" 23 5
assert_case cleanup_case "$TMP/exp-cleanup.txt" 19 15

# Raw stub output must never enter the public event stream.
if grep -q "SYNTHETIC_RAW_ERROR_MARKER" "$TMP/nonzero_case/events.txt"; then fail "raw_marker_in_events"; fi

# All-green receipts: reuse the real acceptance script verbatim.
ghout="$TMP/github_output.txt"
ghsum="$TMP/github_summary.md"
public="$TMP/check-public.txt"
: > "$ghout"
: > "$ghsum"
GITHUB_OUTPUT="$ghout" GITHUB_STEP_SUMMARY="$ghsum" \
  bash "$CHECK" "$TMP/green_case/results" "${targets[@]}" >"$public"
passes=$(grep -c "^FUZZ_TARGET_PASS " "$public" || true)
[[ "$passes" == "15" ]] || fail "receipt_passes=$passes want=15"
grep -q "^verified=true$" "$ghout" || fail "verified_output_missing"
[[ $(grep -c -- "- .* PASS" "$ghsum" || true) == "15" ]] || fail "summary_pass_lines"
if grep -q "SYNTHETIC_RAW_ERROR_MARKER" "$public"; then fail "marker_in_public_receipt"; fi

echo "REGRESSION_PASS nonzero=23 missing_pass=1 tee_fail=1 double_failure=23 cleanup_only=19 green_receipts=15"