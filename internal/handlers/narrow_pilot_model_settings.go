// Copyright (c) 2026 Law OA Go Project
// Licensed under MIT

package handlers

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"law-oa-go/internal/common"
)

var (
	npSettingsUnavailable = &npError{"MODEL_SETTINGS_UNAVAILABLE", http.StatusServiceUnavailable}
	npSettingsChanged     = &npError{"MODEL_SETTINGS_CHANGED", http.StatusConflict}
)

type npModelSelection struct {
	LLM          json.RawMessage `json:"llm"`
	SavedVersion json.RawMessage `json:"saved_model_version"`
}

func (n *NarrowPilotHandler) selectedModel(c *gin.Context, actor string, s npModelSelection) (*npLLMConfig, *npError) {
	if s.SavedVersion != nil {
		var version *string
		if s.LLM != nil || json.Unmarshal(s.SavedVersion, &version) != nil || version == nil {
			return nil, &npError{"INVALID_REQUEST", http.StatusBadRequest}
		}
		cfg, _, e := n.readModelSettings(c, actor, version)
		return cfg, e
	}
	if s.LLM == nil {
		return nil, nil
	}
	var cfg *npLLMConfig
	d := json.NewDecoder(bytes.NewReader(s.LLM))
	d.DisallowUnknownFields()
	if d.Decode(&cfg) != nil || cfg == nil {
		return nil, &npError{"INVALID_REQUEST", http.StatusBadRequest}
	}
	return cfg, nil
}

func npModelCipher() (cipher.AEAD, *npError) {
	path := os.Getenv("NP_MODEL_KEY_FILE")
	if !filepath.IsAbs(path) {
		return nil, npSettingsUnavailable
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, npSettingsUnavailable
	}
	key, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != 32 {
		return nil, npSettingsUnavailable
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, npSettingsUnavailable
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, npSettingsUnavailable
	}
	return aead, nil
}

func npModelAAD(actor, version string) []byte {
	return []byte("np_model_settings\x00" + actor + "\x00" + version)
}

func (n *NarrowPilotHandler) modelSettingsActor(c *gin.Context) (string, bool) {
	actor, _, _, e := n.session(c, n.db)
	if e != nil {
		npFail(c, e)
		return "", false
	}
	if !n.allowed[actor] {
		npFail(c, &npError{"ASSISTANT_DISABLED", http.StatusForbidden})
		return "", false
	}
	return actor, true
}

func (n *NarrowPilotHandler) readModelSettings(c *gin.Context, actor string, expected *string) (*npLLMConfig, string, *npError) {
	var row struct {
		Version    string
		Ciphertext []byte
	}
	result := n.db.WithContext(c.Request.Context()).Raw("SELECT version, ciphertext FROM np_model_settings WHERE actor_id = ?", actor).Scan(&row)
	if result.Error != nil {
		return nil, "", npSettingsUnavailable
	}
	if expected != nil && (result.RowsAffected == 0 || *expected != row.Version) {
		return nil, "", npSettingsChanged
	}
	if result.RowsAffected == 0 {
		return nil, "", nil
	}
	aead, e := npModelCipher()
	if e != nil {
		return nil, "", e
	}
	// Random-nonce GCM stores both the nonce and authentication tag in the envelope.
	if len(row.Ciphertext) < aead.Overhead() {
		return nil, "", npSettingsUnavailable
	}
	plain, err := aead.Open(nil, nil, row.Ciphertext, npModelAAD(actor, row.Version))
	var cfg npLLMConfig
	if err != nil || json.Unmarshal(plain, &cfg) != nil {
		return nil, "", npSettingsUnavailable
	}
	return &cfg, row.Version, nil
}

func npSettingsResponse(c *gin.Context, cfg *npLLMConfig, version string) {
	data := gin.H{"configured": cfg != nil}
	if cfg != nil {
		data["base_url"], data["model"], data["version"] = cfg.BaseURL, cfg.Model, version
	}
	common.APISuccess(c, data)
}

func (n *NarrowPilotHandler) GetModelSettings(c *gin.Context) {
	actor, ok := n.modelSettingsActor(c)
	if !ok {
		return
	}
	cfg, version, e := n.readModelSettings(c, actor, nil)
	if e != nil {
		npFail(c, e)
		return
	}
	npSettingsResponse(c, cfg, version)
}

func (n *NarrowPilotHandler) PutModelSettings(c *gin.Context) {
	actor, ok := n.modelSettingsActor(c)
	if !ok {
		return
	}
	var body struct {
		npLLMConfig
		Expected *string `json:"expected_version"`
	}
	if !npDecode(c, &body) {
		return
	}
	if body.Expected == nil {
		npFail(c, &npError{"INVALID_REQUEST", http.StatusBadRequest})
		return
	}
	// Report already-stale tabs before DNS/key-file work. The write still checks atomically.
	db := n.db.WithContext(c.Request.Context())
	var existing string
	if err := db.Raw("SELECT version FROM np_model_settings WHERE actor_id = ?", actor).Scan(&existing).Error; err != nil {
		npFail(c, npSettingsUnavailable)
		return
	}
	if existing != *body.Expected {
		npFail(c, npSettingsChanged)
		return
	}
	prepared, e := validateNPModel(body.npLLMConfig)
	if e != nil {
		npFail(c, e)
		return
	}
	if _, e := n.llm.providerIPs(c.Request.Context(), prepared.host); e != nil {
		npFail(c, e)
		return
	}
	aead, e := npModelCipher()
	if e != nil {
		npFail(c, e)
		return
	}
	version := uuid.NewString()
	plain, err := json.Marshal(body.npLLMConfig)
	if err != nil {
		npFail(c, npSettingsUnavailable)
		return
	}
	sealed := aead.Seal(nil, nil, plain, npModelAAD(actor, version))
	var result *gorm.DB
	if *body.Expected == "" {
		result = db.Exec("INSERT INTO np_model_settings (actor_id, version, ciphertext) VALUES (?, ?, ?) ON CONFLICT (actor_id) DO NOTHING", actor, version, sealed)
	} else {
		result = db.Exec("UPDATE np_model_settings SET version = ?, ciphertext = ? WHERE actor_id = ? AND CAST(version AS text) = ?", version, sealed, actor, *body.Expected)
	}
	if npSettingsMutationOK(c, result) {
		npSettingsResponse(c, &body.npLLMConfig, version)
	}
}

func (n *NarrowPilotHandler) DeleteModelSettings(c *gin.Context) {
	actor, ok := n.modelSettingsActor(c)
	if !ok {
		return
	}
	var body struct {
		Expected *string `json:"expected_version"`
	}
	if !npDecode(c, &body) {
		return
	}
	if body.Expected == nil {
		npFail(c, &npError{"INVALID_REQUEST", http.StatusBadRequest})
		return
	}
	result := n.db.WithContext(c.Request.Context()).Exec("DELETE FROM np_model_settings WHERE actor_id = ? AND CAST(version AS text) = ?", actor, *body.Expected)
	if npSettingsMutationOK(c, result) {
		npSettingsResponse(c, nil, "")
	}
}

func npSettingsMutationOK(c *gin.Context, result *gorm.DB) bool {
	if result.Error != nil {
		npFail(c, npSettingsUnavailable)
		return false
	}
	if result.RowsAffected != 1 {
		npFail(c, npSettingsChanged)
		return false
	}
	return true
}
