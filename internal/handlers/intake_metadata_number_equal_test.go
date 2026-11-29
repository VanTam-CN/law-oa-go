// Copyright (c) 2026 Law OA Go Project
// Licensed under MIT

package handlers

import (
	"encoding/json"
	"math"
	"testing"
)

// The exact decimal comparator underpins browser-echo matching, so its
// normalization rules are pinned with fixed vectors: sign, exponent scale,
// trailing zeros, signed zero, and magnitude far beyond int64 must all behave
// like exact rational equality without ever building a float.
func TestMetadataNumbersEqualDecimalMatrix(t *testing.T) {
	cases := []struct {
		name string
		a    string
		b    string
		want bool
	}{
		{"identity", "1", "1", true},
		{"plain equal", "0.1000", "0.1", true},
		{"exponent notation", "0.0000001", "1e-7", true},
		{"negative exponent", "1e-7", "1E-07", true},
		{"trailing zeros are meaningful", "0.00100", "1", false},
		{"trailing zeros equivalent", "100", "1e2", true},
		{"negative mantissa", "-2.5", "-0.25e1", true},
		{"sign differs", "-1", "1", false},
		{"signed zero", "-0", "0", true},
		{"signed zero exponent", "-0e3", "0e-4", true},
		{"wide integer", "9007199254740993", "9007199254740993", true},
		{"wide integer vs rounded", "9007199254740993", "9007199254740992", false},
		{"wide negative", "-9007199254740993", "-9007199254740993", true},
		{"huge exponents", "1e999999", "1e1000000", false},
		{"huge exponents equal", "1e999999", "10e999998", true},
		{"subnormal scale", "0.000000000000000000001", "1e-21", true},
		{"malformed text", "abc", "1", false},
		{"empty", "", "0", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := metadataNumbersEqual(json.Number(tc.a), json.Number(tc.b)); got != tc.want {
				t.Fatalf("metadataNumbersEqual(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

// The advisory lock id must keep the legacy signed reinterpretation of the
// first eight hash bytes. Rolling upgrades rely on one request mapping to
// the same lock across old and new binaries.
func TestNPAdvisoryKeyKeepsLegacySignedMapping(t *testing.T) {
	// Legacy npAdvisoryKey hashes the raw actor and request key joined by a
	// NUL byte. These exact pairs pin both high-bit outcomes on the full
	// public call path, independently of the uint64 helper below.
	rawActorKeys := []struct {
		actor string
		key   string
		want  int64
	}{
		{"42", "narrow-pilot-update:00000000-0000-0000-0000-000000000001", -2567342708575267708},
		{"7", "narrow-pilot-update:00000000-0000-0000-0000-000000000002", 4856599653925598115},
		{"lawyer-42", "draft-request-key-a", -5837813322098771645},
		{"assistant-7", "draft-request-key-b", -9126566147828232359},
		{"actor-with-long-identifier", "request/key:with-separators", -54814159845642502},
		{"1009", "save-00000000-0000-0000-0000-00000000abcd", 1501848586248504410},
	}
	for _, tc := range rawActorKeys {
		t.Run("actor key "+tc.actor+"/"+tc.key, func(t *testing.T) {
			if got := npAdvisoryKey(tc.actor, tc.key); got != tc.want {
				t.Fatalf("npAdvisoryKey(%q, %q) = %d, want %d", tc.actor, tc.key, got, tc.want)
			}
		})
	}
	cases := []struct {
		name string
		raw  uint64
		want int64
	}{
		{"positive", 0x0123456789abcdef, 0x0123456789abcdef},
		{"sign bit with low bits", 0x8000000000000001, math.MinInt64 + 1},
		{"sign bit only", 0x8000000000000000, math.MinInt64},
		{"max positive", 0x7fffffffffffffff, math.MaxInt64},
		{"all ones", 0xffffffffffffffff, -1},
		{"legacy low bits", 0x00000000000000ff, 0xff},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := npAdvisoryLockID(tc.raw)
			if got != tc.want {
				t.Fatalf("lock id = %d, want %d (raw 0x%x)", got, tc.want, tc.raw)
			}
		})
	}
}
