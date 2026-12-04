package handlers

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
)

type npShapeReason string

const (
	npObjectExpected   npShapeReason = "object_expected"
	npFieldsMissing    npShapeReason = "fields_missing"
	npFieldsWrongType  npShapeReason = "not_array"
	npRowsUnusable     npShapeReason = "rows_unusable"
	npNoVerifiedFields npShapeReason = "no_verified_fields"
)

func readNPIntakePreview(content string, statements []string, key string, prompts ...string) (npVerifiedPreview, *npError, npShapeReason) {
	strict, e := parseNPIntakePreview(content, statements, key, prompts...)
	if e == nil {
		// A strict clarification-only response may legitimately ask about a missing field.
		if strict.verifiedFields == 0 && !strict.clarificationOnly {
			return npVerifiedPreview{}, npPreviewShape, npNoVerifiedFields
		}
		return strict, nil, ""
	}
	if e != npPreviewShape {
		return npVerifiedPreview{}, e, ""
	}

	// Strict parsing already checked the byte budget, fence, UTF-8, duplicate keys and trailing JSON.
	d := json.NewDecoder(strings.NewReader(npUnfencePreview(content)))
	d.UseNumber()
	var value any
	if d.Decode(&value) != nil {
		return npVerifiedPreview{}, npPreviewFormat, ""
	}
	if npPreviewContainsSecret(value, key) {
		return npVerifiedPreview{}, &npError{"LLM_SENSITIVE_CONTENT_REJECTED", http.StatusBadGateway}, ""
	}
	object, ok := value.(map[string]any)
	if !ok {
		return npVerifiedPreview{}, npPreviewShape, npObjectExpected
	}
	fields, exists := object["fields"]
	if !exists {
		return npVerifiedPreview{}, npPreviewShape, npFieldsMissing
	}

	var rows []npPreviewField
	appendRow := func(name string, input any) {
		entry, _ := input.(map[string]any)
		if npIntakeQuestions[name] == "" {
			return
		}
		if explicit, exists := entry["key"]; exists && explicit != name {
			return
		}
		value, _ := entry["value"].(string)
		quote, _ := entry["quote"].(string)
		if strings.TrimSpace(value) != "" && strings.TrimSpace(quote) != "" {
			rows = append(rows, npPreviewField{name, value, quote})
		}
	}
	switch fields := fields.(type) {
	case []any:
		for _, input := range fields {
			entry, _ := input.(map[string]any)
			name, _ := entry["key"].(string)
			appendRow(name, entry)
		}
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			appendRow(name, fields[name])
		}
	default:
		return npVerifiedPreview{}, npPreviewShape, npFieldsWrongType
	}
	if len(rows) == 0 {
		return npVerifiedPreview{}, npPreviewShape, npRowsUnusable
	}
	var questions []*string
	items, _ := object["questions"].([]any)
	for _, item := range items {
		if field, ok := item.(string); ok {
			questions = append(questions, &field)
		}
	}
	verified, e := verifyNPPreviewRows(rows, questions, statements, key, false, prompts)
	if e != nil {
		return npVerifiedPreview{}, e, ""
	}
	if verified.verifiedFields == 0 {
		return npVerifiedPreview{}, npPreviewShape, npNoVerifiedFields
	}
	return verified, nil, ""
}

// Check decoded strings even in metadata and skipped rows, including JSON-escaped keys.
func npPreviewContainsSecret(value any, key string) bool {
	switch v := value.(type) {
	case string:
		return strings.Contains(v, key)
	case []any:
		for _, item := range v {
			if npPreviewContainsSecret(item, key) {
				return true
			}
		}
	case map[string]any:
		for name, item := range v {
			if strings.Contains(name, key) || npPreviewContainsSecret(item, key) {
				return true
			}
		}
	}
	return false
}
