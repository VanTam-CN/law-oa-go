package handlers

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"law-oa-go/internal/common"
	"law-oa-go/internal/middleware"
	"law-oa-go/internal/models"
)

const intakeReviewedSourcesKey = "intake_reviewed_sources"

func activeReviewingLawyer(c *gin.Context, db *gorm.DB, actor, owner string) error {
	role, _ := middleware.GetCurrentRole(c)
	if role != "lawyer" || owner != actor {
		return gorm.ErrRecordNotFound
	}
	return db.WithContext(c.Request.Context()).Select("id").Clauses(clause.Locking{Strength: "SHARE"}).
		Where("id = ? AND role = ? AND status = ?", actor, "lawyer", "active").Take(&models.User{}).Error
}

func authorizeReviewedWrite(c *gin.Context, db *gorm.DB, actor, owner string) bool {
	err := activeReviewingLawyer(c, db, actor, owner)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		forbidObjectAccess(c)
	} else if err != nil {
		common.NewAPIError(c, 503, "INTAKE_REVIEWER_UNAVAILABLE", "无法核对律师身份")
	}
	return err == nil
}

func reviewedFieldValue(key string, description any, metadata map[string]any) (string, bool) {
	var raw any
	switch key {
	case "description":
		raw = description
		if data, ok := raw.([]byte); ok {
			raw = string(data)
		}
	case "representationNote":
		raw = metadata["representation_note"]
	case "disputeDate":
		raw = metadata["dispute_date"]
	default:
		return "", false
	}
	s, _ := raw.(string)
	return s, true
}

func validReviewedSource(raw any, target string) bool {
	entry, ok := raw.(map[string]any)
	if !ok || len(entry) != 3 {
		return false
	}
	value, ok := entry["value"].(string)
	quote, _ := entry["quote"].(string)
	refs, _ := entry["sources"].([]any)
	if !ok || value != target || strings.TrimSpace(value) == "" || strings.TrimSpace(quote) == "" ||
		strings.ContainsRune(value, 0) || strings.ContainsRune(quote, 0) || utf8.RuneCountInString(quote) > npChatMaxMessageChars || len(refs) < 1 || len(refs) > 8 {
		return false
	}
	var seen [9]bool
	for _, ref := range refs {
		number, ok := ref.(json.Number)
		if !ok {
			return false
		}
		i, err := number.Int64()
		if err != nil || i < 1 || i > 8 || seen[i] {
			return false
		}
		seen[i] = true
	}
	return true
}

func validStoredReviewedSources(description any, metadata map[string]any) map[string]any {
	result := make(map[string]any)
	stored, _ := metadata[intakeReviewedSourcesKey].(map[string]any)
	for key, entry := range stored {
		if value, ok := reviewedFieldValue(key, description, metadata); ok && validReviewedSource(entry, value) {
			result[key] = entry
		}
	}
	return result
}

func applyReviewedSources(c *gin.Context, metadata map[string]any, description any, payload map[string]any) bool {
	sources := validStoredReviewedSources(description, metadata)
	if raw, sent := payload["reviewed_sources"]; sent {
		patch, ok := raw.(map[string]any)
		if !ok {
			common.APIBadRequest(c, "律师核对引文无效", "需要按字段提交核对引文")
			return false
		}
		for key, entry := range patch {
			value, known := reviewedFieldValue(key, description, metadata)
			if !known || (entry != nil && !validReviewedSource(entry, value)) {
				common.APIBadRequest(c, "律师核对引文无效", "请核对字段值、引文和来源序号")
				return false
			}
			if entry == nil {
				delete(sources, key)
			} else {
				sources[key] = entry
			}
		}
	}
	delete(metadata, intakeReviewedSourcesKey)
	if len(sources) > 0 {
		metadata[intakeReviewedSourcesKey] = sources
	}
	return true
}

func rejectReviewedMetadata(c *gin.Context, raw any) bool {
	if _, found := stripReviewedFields(raw); found {
		common.APIBadRequest(c, "接案元数据包含保留字段", "核对引文须通过顶层 reviewed_sources 提交")
		return true
	}
	return false
}

// Snapshots can embed an older metadata column as serialized JSON. Preserve its wire shape.
func stripReviewedFields(value any) (any, bool) {
	switch v := value.(type) {
	case gin.H:
		return stripReviewedFields(map[string]any(v))
	case map[string]any:
		var clean map[string]any
		for k, item := range v {
			if k == intakeReviewedSourcesKey || k == "reviewed_sources" {
				if clean == nil {
					clean = maps.Clone(v)
				}
				delete(clean, k)
			} else if next, changed := stripReviewedFields(item); changed {
				if clean == nil {
					clean = maps.Clone(v)
				}
				clean[k] = next
			}
		}
		if clean != nil {
			return clean, true
		}
	case []any:
		var clean []any
		for i, item := range v {
			if next, changed := stripReviewedFields(item); changed {
				if clean == nil {
					clean = slices.Clone(v)
				}
				clean[i] = next
			}
		}
		if clean != nil {
			return clean, true
		}
	case []byte:
		if next, changed := stripReviewedFields(string(v)); changed {
			return []byte(next.(string)), true
		}
	case string:
		text := strings.TrimSpace(v)
		if len(text) == 0 || (text[0] != '{' && text[0] != '[' && text[0] != '"') {
			break
		}
		var decoded any
		if decodeIntakeMetadataJSON([]byte(text), &decoded) != nil {
			if strings.Contains(text, intakeReviewedSourcesKey) || strings.Contains(text, "reviewed_sources") {
				return "已脱敏", true
			}
			break
		}
		if next, changed := stripReviewedFields(decoded); changed {
			wire, _ := json.Marshal(next)
			return string(wire), true
		}
	}
	return value, false
}
