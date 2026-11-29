#!/usr/bin/env bash
# Only a target's real Go PASS can produce the matrix receipt.
set -euo pipefail
[[ $# -ge 2 ]] || { echo "Missing fuzz targets" >&2; exit 1; }
dir=$1
shift
cd "$dir"
for target in "$@"; do
  [[ "$target" =~ ^Fuzz_[A-Za-z0-9_]+$ ]] || { echo "Invalid target name" >&2; exit 1; }
  grep -Eq "^--- PASS: ${target} [(]" "fuzz-$target.log" || { echo "Missing PASS for $target" >&2; exit 1; }
  echo "FUZZ_TARGET_PASS $target"
  echo "- $target PASS" >> "$GITHUB_STEP_SUMMARY"
done
echo 'verified=true' >> "$GITHUB_OUTPUT"
