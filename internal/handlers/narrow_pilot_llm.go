package handlers

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/net/idna"

	"law-oa-go/internal/common"
)

const (
	npLLMTimeout    = 38 * time.Second
	npLLMMaxBody    = 64 << 10
	npLLMMaxReply   = 12 << 10
	npLLMRateWindow = time.Minute
	npLLMRateLimit  = 6
)

type npLLMConfig struct {
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	APIKey  string `json:"api_key"`
}

type npLLMResult struct {
	Description string
	FollowUp    *string
}

var (
	errNPDNSLookup       = errors.New("provider DNS lookup failed")
	errNPNonPublicAnswer = errors.New("provider DNS answer is not public")
)

type npIPResolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}

type npHTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

type npLLMClient struct {
	resolver npIPResolver
	// doer is a test seam. Production uses a transport pinned to validated IPs.
	doer    npHTTPDoer
	timeout time.Duration
}

func newNPLLMClient() *npLLMClient {
	return &npLLMClient{resolver: net.DefaultResolver, timeout: npLLMTimeout}
}

type npPreparedURL struct {
	endpoint string
	host     string
	origin   string
}

// Model names and base URLs are returned to the browser after a save.
func npContainsModelKey(value, key string) bool {
	for {
		if strings.Contains(value, key) {
			return true
		}
		decoded, err := url.PathUnescape(value)
		if err != nil || decoded == value {
			return false
		}
		value = decoded
	}
}

func normalizeLLMHost(raw string) (string, error) {
	if raw == "" || strings.ContainsAny(raw, "%\\\r\n\t ") {
		return "", errors.New("invalid host")
	}
	host, err := idna.Lookup.ToASCII(strings.TrimSuffix(strings.ToLower(raw), "."))
	if err != nil || len(host) > 253 || !strings.Contains(host, ".") || net.ParseIP(host) != nil {
		return "", errors.New("invalid host")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", errors.New("invalid host")
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return "", errors.New("invalid host")
			}
		}
	}
	return host, nil
}

func parseHTTPSOrigin(raw string) (string, string, error) {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", "", errors.New("invalid origin")
	}
	if u.Port() != "" && u.Port() != "443" {
		return "", "", errors.New("invalid port")
	}
	host, err := normalizeLLMHost(u.Hostname())
	if err != nil {
		return "", "", err
	}
	return "https://" + host, host, nil
}

func npAllowedLLMOrigins() (map[string]struct{}, error) {
	origins := []string{
		"https://api.openai.com",
		"https://api.deepseek.com",
		"https://dashscope.aliyuncs.com",
		"https://dashscope-intl.aliyuncs.com",
		"https://open.bigmodel.cn",
	}
	for _, raw := range strings.Split(os.Getenv("NP_LLM_ALLOWED_ORIGINS"), ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		origin, _, err := parseHTTPSOrigin(raw)
		if err != nil {
			return nil, errors.New("invalid allowed origin")
		}
		u, _ := url.Parse(raw)
		if u.Path != "" && u.Path != "/" {
			return nil, errors.New("allowed entries must be exact origins")
		}
		origins = append(origins, origin)
	}
	allowed := make(map[string]struct{}, len(origins))
	for _, raw := range origins {
		origin, _, err := parseHTTPSOrigin(raw)
		if err != nil {
			return nil, errors.New("invalid built-in origin")
		}
		allowed[origin] = struct{}{}
	}
	return allowed, nil
}

func prepareNPURL(cfg npLLMConfig) (npPreparedURL, error) {
	if len(cfg.BaseURL) == 0 || len(cfg.BaseURL) > 2048 || strings.TrimSpace(cfg.BaseURL) != cfg.BaseURL {
		return npPreparedURL{}, errors.New("invalid URL")
	}
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return npPreparedURL{}, errors.New("invalid URL")
	}
	origin, host, err := parseHTTPSOrigin(u.Scheme + "://" + u.Host)
	if err != nil {
		return npPreparedURL{}, errors.New("invalid origin")
	}
	allowed, err := npAllowedLLMOrigins()
	if err != nil {
		return npPreparedURL{}, errors.New("invalid allowlist")
	}
	if _, ok := allowed[origin]; !ok {
		return npPreparedURL{}, errors.New("origin not allowed")
	}
	path := u.Path
	if u.RawPath != "" {
		decoded, decodeErr := url.PathUnescape(u.RawPath)
		if decodeErr != nil || decoded != path {
			return npPreparedURL{}, errors.New("invalid path")
		}
	}
	if strings.ContainsAny(path, "\\\r\n\x00") || strings.Contains(path, "//") {
		return npPreparedURL{}, errors.New("invalid path")
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return npPreparedURL{}, errors.New("invalid path")
		}
	}
	path = strings.TrimRight(path, "/")
	if strings.HasSuffix(path, "/chat/completions") {
		return npPreparedURL{}, errors.New("base URL must omit endpoint")
	}
	if path == "" {
		path = "/chat/completions"
	} else {
		path += "/chat/completions"
	}
	return npPreparedURL{endpoint: origin + path, host: host, origin: origin}, nil
}

var npNonPublicPrefixes = mustNPPrefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
	"172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16",
	"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
	"::/128", "::1/128", "::ffff:0:0/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64",
	"2001::/23", "2001:db8::/32", "2002::/16", "fc00::/7", "fe80::/10", "ff00::/8",
)

func mustNPPrefixes(raw ...string) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, len(raw))
	for _, s := range raw {
		prefixes = append(prefixes, netip.MustParsePrefix(s))
	}
	return prefixes
}

func npPublicIP(ip net.IP) (netip.Addr, bool) {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return netip.Addr{}, false
	}
	addr = addr.Unmap()
	if !addr.IsValid() || !addr.IsGlobalUnicast() {
		return netip.Addr{}, false
	}
	if addr.Is6() && !netip.MustParsePrefix("2000::/3").Contains(addr) {
		return netip.Addr{}, false
	}
	for _, prefix := range npNonPublicPrefixes {
		if prefix.Contains(addr) {
			return netip.Addr{}, false
		}
	}
	return addr, true
}

func (c *npLLMClient) resolvePinned(ctx context.Context, host string) ([]netip.Addr, error) {
	resolver := c.resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	answers, err := resolver.LookupIPAddr(ctx, host)
	if err != nil || len(answers) == 0 {
		return nil, errNPDNSLookup
	}
	ips := make([]netip.Addr, 0, len(answers))
	seen := map[netip.Addr]struct{}{}
	for _, answer := range answers {
		ip, ok := npPublicIP(answer.IP)
		if !ok {
			return nil, errNPNonPublicAnswer
		}
		if _, exists := seen[ip]; !exists {
			seen[ip] = struct{}{}
			ips = append(ips, ip)
		}
	}
	return ips, nil
}

func (c *npLLMClient) providerIPs(ctx context.Context, host string) ([]netip.Addr, *npError) {
	ips, err := c.resolvePinned(ctx, host)
	if errors.Is(err, errNPNonPublicAnswer) {
		return nil, &npError{"LLM_BASE_URL_INVALID", http.StatusBadRequest}
	}
	if err != nil {
		return nil, &npError{"LLM_NETWORK_ERROR", http.StatusBadGateway}
	}
	return ips, nil
}

func npPinnedTransport(host string, ips []netip.Addr) *http.Transport {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy:                 nil,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: npLLMTimeout,
		DisableKeepAlives:     true,
		DialContext:           npPinnedDialContext(host, ips, dialer.DialContext),
	}
}

func npPinnedDialContext(host string, ips []netip.Addr, dial func(context.Context, string, string) (net.Conn, error)) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		dialHost, port, err := net.SplitHostPort(address)
		if err != nil || !strings.EqualFold(dialHost, host) || port != "443" {
			return nil, errors.New("destination rejected")
		}
		var last error
		for _, ip := range ips {
			if strings.HasSuffix(network, "4") && !ip.Is4() || strings.HasSuffix(network, "6") && !ip.Is6() {
				continue
			}
			conn, dialErr := dial(ctx, network, net.JoinHostPort(ip.String(), "443"))
			if dialErr == nil {
				return conn, nil
			}
			last = dialErr
		}
		if last == nil {
			last = errors.New("no compatible public address")
		}
		return nil, last
	}
}

func npSafeHTTPClient(host string, ips []netip.Addr, timeout time.Duration) *http.Client {
	transport := npPinnedTransport(host, ips)
	return &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
}

type npChatRequest struct {
	Model          string            `json:"model"`
	Messages       []npChatMessage   `json:"messages"`
	Temperature    float64           `json:"temperature"`
	MaxTokens      int               `json:"max_tokens"`
	Stream         bool              `json:"stream"`
	ResponseFormat map[string]string `json:"response_format,omitempty"`
}

type npChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type npChatResponse struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      *struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func validateNPModel(cfg npLLMConfig) (npPreparedURL, *npError) {
	if len(cfg.Model) == 0 || len(cfg.Model) > 120 || strings.TrimSpace(cfg.Model) != cfg.Model || strings.IndexFunc(cfg.Model, unicode.IsControl) >= 0 {
		return npPreparedURL{}, &npError{"LLM_MODEL_UNAVAILABLE", http.StatusBadRequest}
	}
	if len(cfg.APIKey) < 8 || len(cfg.APIKey) > 4096 || strings.TrimSpace(cfg.APIKey) != cfg.APIKey || strings.IndexFunc(cfg.APIKey, unicode.IsControl) >= 0 {
		return npPreparedURL{}, &npError{"LLM_API_KEY_INVALID", http.StatusBadRequest}
	}
	if len(cfg.BaseURL) > 2048 {
		return npPreparedURL{}, &npError{"LLM_BASE_URL_INVALID", http.StatusBadRequest}
	}
	if npContainsModelKey(cfg.BaseURL, cfg.APIKey) || npContainsModelKey(cfg.Model, cfg.APIKey) {
		return npPreparedURL{}, &npError{"LLM_SENSITIVE_CONTENT_REJECTED", http.StatusBadRequest}
	}
	prepared, err := prepareNPURL(cfg)
	if err != nil {
		return npPreparedURL{}, &npError{"LLM_BASE_URL_INVALID", http.StatusBadRequest}
	}
	return prepared, nil
}

func (c *npLLMClient) complete(ctx context.Context, cfg npLLMConfig, originals []string, current, previousQuestion, expectedOrigin string, modelTest bool) (npLLMResult, *npError) {
	if !modelTest && cfg.APIKey != "" {
		for _, original := range originals {
			if strings.Contains(original, cfg.APIKey) {
				return npLLMResult{}, &npError{"LLM_SENSITIVE_CONTENT_REJECTED", http.StatusBadRequest}
			}
		}
		if strings.Contains(current, cfg.APIKey) {
			return npLLMResult{}, &npError{"LLM_SENSITIVE_CONTENT_REJECTED", http.StatusBadRequest}
		}
	}
	var userContent string
	if modelTest {
		userContent = `{"test":"ping","instruction":"Reply with a short JSON object confirming receipt; do not add facts."}`
	} else {
		payload, _ := json.Marshal(struct {
			AcceptedOriginals []string `json:"accepted_originals"`
			CurrentOriginal   string   `json:"current_original"`
		}{AcceptedOriginals: originals, CurrentOriginal: current})
		userContent = string(payload)
	}
	systemPrompt := "请用简体中文，只返回含 description（字符串）和 follow_up（字符串或 null）的 JSON 对象。description 只能依据用户原话整理，后续原话如有更正，以新内容为准，不得恢复被更正内容；不得补充事实、法律结论、引文或来源；缺项标为待核实。最多提出一个简短追问，不需要强制使用问号；没有追问时 follow_up 为 null。该草稿仅供人工复核，不代表已应用或写入。"
	if modelTest {
		systemPrompt = "这是合成连通性 ping。请用简体中文，只返回含 description（简短确认字符串）和 follow_up（null）的 JSON 对象，不要添加事实。"
	}
	messages := []npChatMessage{{Role: "system", Content: systemPrompt}}
	if previousQuestion != "" && !modelTest {
		messages = append(messages, npChatMessage{Role: "assistant", Content: "上一轮向用户展示的追问（仅用于理解本轮简短回答，不是事实来源）：" + previousQuestion})
	}
	messages = append(messages, npChatMessage{Role: "user", Content: userContent})
	content, e := c.completion(ctx, cfg, messages, expectedOrigin, true)
	if e != nil {
		return npLLMResult{}, e
	}
	parsed, err := parseNPLLMOutput(content)
	if err != nil {
		return npLLMResult{}, &npError{"LLM_RESPONSE_INVALID", http.StatusBadGateway}
	}
	if strings.Contains(parsed.Description, cfg.APIKey) || parsed.FollowUp != nil && strings.Contains(*parsed.FollowUp, cfg.APIKey) {
		return npLLMResult{}, &npError{"LLM_SENSITIVE_CONTENT_REJECTED", http.StatusBadGateway}
	}
	return parsed, nil
}

func (c *npLLMClient) completion(ctx context.Context, cfg npLLMConfig, messages []npChatMessage, expectedOrigin string, jsonObject bool) (string, *npError) {
	prepared, configErr := validateNPModel(cfg)
	if configErr != nil {
		return "", configErr
	}
	if expectedOrigin != "" && prepared.origin != expectedOrigin {
		return "", &npError{"LLM_ORIGIN_MISMATCH", http.StatusConflict}
	}
	for _, message := range messages {
		if strings.Contains(message.Content, cfg.APIKey) {
			return "", &npError{"LLM_SENSITIVE_CONTENT_REJECTED", http.StatusBadRequest}
		}
	}
	ips, resolveErr := c.providerIPs(ctx, prepared.host)
	if resolveErr != nil {
		return "", resolveErr
	}
	requestBody := npChatRequest{Model: cfg.Model, Messages: messages, Temperature: 0.1, MaxTokens: 4096}
	if jsonObject {
		requestBody.ResponseFormat = map[string]string{"type": "json_object"}
	}
	body, err := json.Marshal(requestBody)
	if err != nil {
		return "", &npError{"LLM_NETWORK_ERROR", http.StatusBadGateway}
	}
	if strings.Contains(string(body), cfg.APIKey) {
		return "", &npError{"LLM_SENSITIVE_CONTENT_REJECTED", http.StatusBadRequest}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, prepared.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", &npError{"LLM_NETWORK_ERROR", http.StatusBadGateway}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	timeout := c.timeout
	if timeout <= 0 || timeout > npLLMTimeout {
		timeout = npLLMTimeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req = req.WithContext(callCtx)
	var response *http.Response
	if c.doer != nil {
		response, err = c.doer.Do(req)
	} else {
		client := npSafeHTTPClient(prepared.host, ips, timeout)
		defer client.Transport.(*http.Transport).CloseIdleConnections()
		response, err = client.Do(req)
	}
	if err != nil || response == nil {
		if errors.Is(err, context.DeadlineExceeded) || ctx.Err() == context.DeadlineExceeded {
			return "", &npError{"LLM_NETWORK_ERROR", http.StatusGatewayTimeout}
		}
		return "", &npError{"LLM_NETWORK_ERROR", http.StatusBadGateway}
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		switch response.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return "", &npError{"LLM_API_KEY_INVALID", http.StatusBadGateway}
		case http.StatusNotFound, http.StatusBadRequest:
			return "", &npError{"LLM_MODEL_UNAVAILABLE", http.StatusBadGateway}
		case http.StatusTooManyRequests:
			return "", &npError{"LLM_RATE_LIMITED", http.StatusTooManyRequests}
		case http.StatusRequestTimeout, http.StatusGatewayTimeout:
			return "", &npError{"LLM_NETWORK_ERROR", http.StatusGatewayTimeout}
		default:
			return "", &npError{"LLM_NETWORK_ERROR", http.StatusBadGateway}
		}
	}
	providerBody, err := io.ReadAll(io.LimitReader(response.Body, npLLMMaxBody+1))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || callCtx.Err() == context.DeadlineExceeded {
			return "", &npError{"LLM_NETWORK_ERROR", http.StatusGatewayTimeout}
		}
		return "", &npError{"LLM_NETWORK_ERROR", http.StatusBadGateway}
	}
	if len(providerBody) > npLLMMaxBody {
		return "", &npError{"LLM_RESPONSE_INVALID", http.StatusBadGateway}
	}
	if bytes.Contains(providerBody, []byte(cfg.APIKey)) {
		return "", &npError{"LLM_SENSITIVE_CONTENT_REJECTED", http.StatusBadGateway}
	}
	var envelope npChatResponse
	if json.Unmarshal(providerBody, &envelope) != nil || len(envelope.Choices) != 1 {
		return "", &npError{"LLM_RESPONSE_INVALID", http.StatusBadGateway}
	}
	choice := envelope.Choices[0]
	if choice.FinishReason == "length" {
		return "", npCompletionTruncated
	}
	if choice.FinishReason != "stop" || choice.Message == nil {
		return "", &npError{"LLM_RESPONSE_INVALID", http.StatusBadGateway}
	}
	content := choice.Message.Content
	if strings.TrimSpace(content) == "" {
		return "", npCompletionEmpty
	}
	if strings.Contains(content, cfg.APIKey) {
		return "", &npError{"LLM_SENSITIVE_CONTENT_REJECTED", http.StatusBadGateway}
	}
	return content, nil
}

func parseNPLLMOutput(content string) (npLLMResult, error) {
	if len(content) == 0 || len(content) > npLLMMaxReply || !utf8.ValidString(content) || rejectDuplicateJSONKeys([]byte(content)) != nil {
		return npLLMResult{}, errors.New("invalid model output")
	}
	var output struct {
		Description string  `json:"description"`
		FollowUp    *string `json:"follow_up"`
	}
	decoder := json.NewDecoder(strings.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&output); err != nil {
		return npLLMResult{}, err
	}
	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		return npLLMResult{}, errors.New("trailing JSON")
	}
	description := strings.TrimSpace(output.Description)
	if description == "" || utf8.RuneCountInString(description) > 1600 || strings.ContainsRune(description, '\x00') {
		return npLLMResult{}, errors.New("description outside bounds")
	}
	if output.FollowUp != nil {
		follow := strings.TrimSpace(*output.FollowUp)
		if follow == "" {
			output.FollowUp = nil
		} else {
			if utf8.RuneCountInString(follow) > 300 || strings.ContainsAny(follow, "\r\n\x00") || strings.Count(follow, "?")+strings.Count(follow, "？") > 1 {
				return npLLMResult{}, errors.New("follow-up outside bounds")
			}
			output.FollowUp = &follow
		}
	}
	return npLLMResult{Description: description, FollowUp: output.FollowUp}, nil
}

func rejectDuplicateJSONKeys(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var read func() error
	read = func() error {
		token, err := d.Token()
		if err != nil {
			return err
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]struct{}{}
			for d.More() {
				keyToken, err := d.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return errors.New("invalid object key")
				}
				if _, exists := seen[key]; exists {
					return errors.New("duplicate object key")
				}
				seen[key] = struct{}{}
				if err := read(); err != nil {
					return err
				}
			}
			end, err := d.Token()
			if err != nil || end != json.Delim('}') {
				return errors.New("invalid object")
			}
		case '[':
			for d.More() {
				if err := read(); err != nil {
					return err
				}
			}
			end, err := d.Token()
			if err != nil || end != json.Delim(']') {
				return errors.New("invalid array")
			}
		default:
			return errors.New("invalid delimiter")
		}
		return nil
	}
	if err := read(); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}

func (n *NarrowPilotHandler) allowLLM(actor string) bool {
	n.rateMu.Lock()
	defer n.rateMu.Unlock()
	now := time.Now()
	cutoff := now.Add(-npLLMRateWindow)
	kept := n.rateLog[actor][:0]
	for _, at := range n.rateLog[actor] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) >= npLLMRateLimit {
		n.rateLog[actor] = kept
		return false
	}
	n.rateLog[actor] = append(kept, now)
	return true
}

func (n *NarrowPilotHandler) ModelTest(c *gin.Context) {
	actor, ok := n.modelSettingsActor(c)
	if !ok {
		return
	}
	var body npModelSelection
	if !npDecode(c, &body) {
		return
	}
	cfg, e := n.selectedModel(c, actor, body)
	if e != nil {
		npFail(c, e)
		return
	}
	if cfg == nil {
		npFail(c, &npError{"INVALID_REQUEST", http.StatusBadRequest})
		return
	}
	if !n.allowLLM(actor) {
		npFail(c, &npError{"LLM_RATE_LIMITED", http.StatusTooManyRequests})
		return
	}
	if _, e := n.llm.complete(c.Request.Context(), *cfg, nil, "", "", "", true); e != nil {
		npFail(c, e)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusOK, map[string]interface{}{"success": true, "data": map[string]bool{"ok": true}})
}

func (n *NarrowPilotHandler) turnWithLLM(c *gin.Context, actor, access, requestID string, version int, text string, cfg npLLMConfig) {
	id := c.Param("id")
	// Preserve the normal unavailable response for missing, expired, or foreign
	// contexts, while allowing the owning live session to distinguish a turn
	// already doing provider work from a stale context.
	n.mu.Lock()
	x := n.contexts[id]
	if x == nil || x.Actor != actor || x.Access != access || !time.Now().Before(npExpiry(x)) || x.Saving {
		n.mu.Unlock()
		npFail(c, &npError{"CONTEXT_UNAVAILABLE", http.StatusConflict})
		return
	}
	if x.LLMInFlight {
		n.mu.Unlock()
		npFail(c, &npError{"TURN_IN_PROGRESS", http.StatusConflict})
		return
	}
	n.mu.Unlock()

	prepared, configErr := validateNPModel(cfg)
	if configErr != nil {
		npFail(c, configErr)
		return
	}
	origin := prepared.origin
	n.mu.Lock()
	x = n.contexts[id]
	if x == nil || x.Actor != actor || x.Access != access || !time.Now().Before(npExpiry(x)) || x.Saving {
		n.mu.Unlock()
		npFail(c, &npError{"CONTEXT_UNAVAILABLE", http.StatusConflict})
		return
	}
	if x.LLMInFlight {
		n.mu.Unlock()
		npFail(c, &npError{"TURN_IN_PROGRESS", http.StatusConflict})
		return
	}
	if prior, ok := x.Replays[requestID]; ok {
		view := npView(x)
		modeMatches := prior.Mode == "llm" && x.Mode == "llm"
		originMatches := prior.Origin == origin && x.LLMOrigin == origin
		n.mu.Unlock()
		if !modeMatches {
			npFail(c, &npError{"CONTEXT_MODE_MISMATCH", http.StatusConflict})
			return
		}
		if !originMatches {
			npFail(c, &npError{"LLM_ORIGIN_MISMATCH", http.StatusConflict})
			return
		}
		if prior.Body != text || prior.Version != version {
			npFail(c, &npError{"TURN_KEY_REUSED", http.StatusConflict})
			return
		}
		common.APISuccess(c, view)
		return
	}
	if x.Version != version {
		n.mu.Unlock()
		npFail(c, &npError{"CONTEXT_STALE", http.StatusConflict})
		return
	}
	if x.Mode != "" && x.Mode != "llm" {
		n.mu.Unlock()
		npFail(c, &npError{"CONTEXT_MODE_MISMATCH", http.StatusConflict})
		return
	}
	if x.Mode == "llm" && x.LLMOrigin != origin {
		n.mu.Unlock()
		npFail(c, &npError{"LLM_ORIGIN_MISMATCH", http.StatusConflict})
		return
	}
	if len(x.Sources) >= 8 || time.Until(npExpiry(x)) < 45*time.Second {
		n.mu.Unlock()
		npFail(c, &npError{"CONTEXT_BUDGET_EXHAUSTED", http.StatusConflict})
		return
	}
	if !n.allowLLM(actor) {
		n.mu.Unlock()
		npFail(c, &npError{"LLM_RATE_LIMITED", http.StatusTooManyRequests})
		return
	}
	total := utf8.RuneCountInString(text)
	originals := make([]string, 0, len(x.Sources))
	for _, source := range x.Sources {
		total += utf8.RuneCountInString(source.Text)
		originals = append(originals, source.Text)
	}
	previousQuestion := x.LastFollowUp
	if total > 20000 {
		n.mu.Unlock()
		npFail(c, &npError{"CONTEXT_BUDGET_EXHAUSTED", http.StatusConflict})
		return
	}
	x.LLMInFlight, x.LLMRequestID, x.LLMText, x.LLMVersion, x.LLMInFlightOrigin = true, requestID, text, version, origin
	n.mu.Unlock()

	result, llmErr := n.llm.complete(c.Request.Context(), cfg, originals, text, previousQuestion, origin, false)
	var recheckErr *npError
	if llmErr == nil {
		_, checkedAccess, e := n.contextAccess(c)
		if e != nil {
			recheckErr = e
		} else if checkedAccess != access {
			recheckErr = &npError{"CONTEXT_UNAVAILABLE", http.StatusConflict}
		}
	}

	n.mu.Lock()
	x = n.contexts[id]
	validReservation := x != nil && x.Actor == actor && x.Access == access && x.LLMInFlight && x.LLMInFlightOrigin == origin && x.LLMRequestID == requestID && x.LLMVersion == version && x.LLMText == text
	if validReservation {
		x.LLMInFlight, x.LLMRequestID, x.LLMText, x.LLMVersion, x.LLMInFlightOrigin = false, "", "", 0, ""
	}
	if llmErr != nil || recheckErr != nil || !validReservation || x == nil || x.Version != version || !time.Now().Before(npExpiry(x)) || x.Saving {
		n.mu.Unlock()
		if recheckErr != nil {
			npFail(c, recheckErr)
		} else if llmErr != nil {
			npFail(c, llmErr)
		} else {
			npFail(c, &npError{"CONTEXT_STALE", http.StatusConflict})
		}
		return
	}
	now := time.Now().UTC()
	x.Sources = append(x.Sources, npSource{ID: uuid.NewString(), Kind: "user_input", Text: text, Turn: len(x.Sources) + 1, EnteredBy: actor, AcceptedAt: now})
	x.Replays[requestID] = npTurnReplay{Body: text, Version: version, Mode: "llm", Origin: origin}
	x.Version++
	x.Touched = now
	x.Mode, x.LLMOrigin = "llm", origin
	description := "据本次录入（待核实）：\n" + result.Description
	x.Candidate = &npCandidate{ID: uuid.NewString(), Description: description, Sources: append([]npSource(nil), x.Sources...), FollowUp: result.FollowUp}
	x.LastFollowUp = ""
	if result.FollowUp != nil {
		x.LastFollowUp = *result.FollowUp
	}
	view := npView(x)
	n.mu.Unlock()
	common.APISuccess(c, view)
}
