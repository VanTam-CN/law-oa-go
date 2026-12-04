package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/gin-gonic/gin"
)

const npPreviewPath = "/api/v1/case-intake-assist/intake-preview"

func TestNPIntakePreviewReadOnly(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	statements := []string{"案名是欠薪咨询，这是劳动争议。", "争议发生于2024年2月29日。"}
	content := `{"fields":[{"key":"title","value":"欠薪咨询","quote":"案名是欠薪咨询"},{"key":"caseType","value":"labor","quote":"这是劳动争议"},{"key":"disputeDate","value":"2024-02-29","quote":"争议发生于2024年2月29日"}],"questions":["jurisdiction"]}`
	calls := 0
	n.llm.doer = npDoerFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		var body npChatRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		want := []npChatMessage{{"system", npPreviewPrompt()}, {"user", strings.Join(statements, "\n\n")}}
		if !reflect.DeepEqual(body.Messages, want) || body.ResponseFormat["type"] != "json_object" || body.MaxTokens != 4096 || body.Model != npTestLLMConfig().Model || req.Header.Get("Authorization") != "Bearer "+npSyntheticAPIKey {
			t.Fatal("unexpected provider request")
		}
		return npResponseDoer(200, npCompletion(content), nil).Do(req)
	})
	changes := func() int {
		t.Helper()
		var count int
		if err := n.db.Raw("SELECT total_changes()").Scan(&count).Error; err != nil {
			t.Fatal(err)
		}
		return count
	}
	before := changes()
	status, out := npCall(t, r, token, "POST", npPreviewPath, gin.H{"saved_model_version": version, "statements": statements})
	data := npData(t, status, out)
	var want map[string]interface{}
	if err := json.Unmarshal([]byte(strings.Replace(content, `["jurisdiction"]`, `["诉讼地是否已经确定？"]`, 1)), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(data, want) || calls != 1 || changes() != before || len(n.contexts) != 0 {
		t.Fatalf("unexpected preview or side effects: %v", data)
	}
}

func TestNPIntakePreviewLocalGuards(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	var calls atomic.Int32
	n.llm.doer = npResponseDoer(200, npCompletion(`{"fields":[],"questions":[]}`), &calls)
	body := gin.H{"statements": []string{"陈述"}}
	check := func(status int, code string) {
		t.Helper()
		got, out := npCall(t, r, token, "POST", npPreviewPath, body)
		npRequireSettingsError(t, got, out, status, code)
		if calls.Load() != 0 {
			t.Fatal("unexpected upstream call")
		}
	}
	check(400, "INVALID_REQUEST")
	body["saved_model_version"] = "stale"
	check(409, "MODEL_SETTINGS_CHANGED")
	body["saved_model_version"] = version
	n.allowed["7"] = false
	check(403, "ASSISTANT_DISABLED")
	n.allowed["7"] = true
	body["llm"] = npTestLLMConfig()
	check(400, "INVALID_REQUEST")
	delete(body, "llm")
	unit := strings.Repeat("🙂", 4000)
	for _, invalid := range [][]string{nil, {" "}, {"a\x00b"}, {unit + "中"}, {unit, unit, unit, unit, "中"}, {"1", "2", "3", "4", "5", "6", "7", "8", "9"}} {
		body["statements"] = invalid
		check(400, "INVALID_REQUEST")
	}
	if !validNPPreviewStatements([]string{unit, unit, unit, unit}) || !validNPPreviewStatements([]string{"1", "2", "3", "4", "5", "6", "7", "8"}) {
		t.Fatal("inclusive limit rejected")
	}
	body["statements"] = []string{npSyntheticAPIKey}
	check(400, "LLM_SENSITIVE_CONTENT_REJECTED")
	body["statements"] = []string{"陈述"}
	for n.allowLLM("7") {
	}
	check(429, "LLM_RATE_LIMITED")
}

func TestNPIntakePreviewEvidence(t *testing.T) {
	valid := []npPreviewField{
		{"title", "纠纷", "合同纠纷"}, {"description", "已经收函", "已经收函"}, {"jurisdiction", "广州", "诉讼地为广州"},
		{"businessArea", "公司与并购", "公司与并购"}, {"subArea", "工程合同", "工程合同"}, {"sourceChannel", "律师转介", "律师转介"},
		{"caseType", "ma", "并购重组"}, {"disputeDate", "2024-02-29", "2024-02-29发生争议"},
	}
	invalid := []npPreviewField{
		{"party", "对方", "对方"}, {"caseType", "劳动争议", "劳动争议"}, {"caseType", "labor", "知识产权"},
		{"businessArea", "金融", "金融"}, {"subArea", "工程", "工程"}, {"sourceChannel", "广告", "广告"},
		{"disputeDate", "2025-02-29", "2025-02-29"}, {"disputeDate", "2026-01-02", "2026-01-03"},
		{"title", "一审已判决", "准备咨询"}, {"jurisdiction", "北京", "广州"}, {"description", "", "空"},
	}
	for _, tc := range []struct {
		fields []npPreviewField
		valid  bool
	}{{valid, true}, {invalid, false}} {
		for _, field := range tc.fields {
			raw, err := json.Marshal(npIntakePreview{[]npPreviewField{field}, []string{}})
			if err != nil {
				t.Fatal(err)
			}
			preview, e := parseNPIntakePreview(string(raw), []string{field.Quote, "第二条"}, npSyntheticAPIKey)
			if e != nil || (len(preview.Fields) == 1) != tc.valid {
				t.Errorf("unexpected validation result for %v: %v", field, e)
			}
		}
	}
	for _, raw := range []string{
		`{"fields":[null],"questions":[]}`, `{"fields":[{"key":"title","value":"甲"}],"questions":[]}`,
		`{"fields":[],"questions":[null]}`, `{"fields":"bad","questions":[]}`, `{"fields":[],"questions":"bad"}`,
		`{"fields":[],"questions":null}`, `{"fields":[]}`, `{"fields":[],"fields":[],"questions":[]}`,
		`{"fields":[],"questions":[],"parties":[]}`,
		`{"fields":[{"key":"party","value":123,"quote":"甲"}],"questions":[]}`,
	} {
		if _, e := parseNPIntakePreview(raw, []string{"甲", "乙"}, npSyntheticAPIKey); e == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestNPIntakePreviewCompletionErrors(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	for _, tc := range []struct{ finish, content, diagnostic, code string }{
		{"length", "", "输出上限", "LLM_OUTPUT_TRUNCATED"}, {"length", `{"fields":[],"questions":[]}`, "输出上限", "LLM_OUTPUT_TRUNCATED"}, {"stop", "  ", "正文", "LLM_EMPTY_REPLY"},
	} {
		var calls atomic.Int32
		raw, _ := json.Marshal(gin.H{"choices": []gin.H{{"finish_reason": tc.finish, "message": gin.H{"content": tc.content, "reasoning_content": "private reasoning"}}}})
		n.llm.doer = npResponseDoer(200, string(raw), &calls)
		status, out := npCall(t, r, token, "POST", npPreviewPath, gin.H{"saved_model_version": version, "statements": []string{"陈述"}})
		npRequireSettingsError(t, status, out, 502, tc.code)
		msg := out["error"].(map[string]interface{})["message"].(string)
		if calls.Load() != 1 || !strings.Contains(msg, tc.diagnostic) || strings.Contains(msg, "private reasoning") {
			t.Fatal("unexpected completion diagnostic")
		}
	}
}

func TestNPPreviewReadDeadline(t *testing.T) {
	client := newNPLLMClient()
	client.resolver = npPublicResolver()
	client.doer = npDoerFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(iotest.ErrReader(context.DeadlineExceeded))}, nil
	})
	_, e := client.completion(context.Background(), npTestLLMConfig(), []npChatMessage{{"user", "陈述"}}, "", true)
	if e == nil || e.Status != http.StatusGatewayTimeout || e.Code != "LLM_NETWORK_ERROR" {
		t.Fatalf("wrong body-read timeout: %v", e)
	}
}

func TestNPIntakePreviewGameInfringementKeepsVerifiedFields(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	const fact = "虚构甲杉社诉虚构乙沙社游戏侵权"
	body := gin.H{"saved_model_version": version, "statements": []string{"新建案情，" + fact + "，请帮我准备接案表"}}
	for _, tc := range []struct{ content, title string }{
		{`{"fields":[{"key":"caseType","value":"intellectual","quote":"游戏侵权"},{"key":"title","value":"游戏侵权","quote":"游戏侵权"},{"key":"plaintiff","value":"虚构甲杉社","quote":"虚构甲杉社"},{"key":"description","value":"法院已经立案","quote":"法院已经立案"}],"questions":["caseType","plaintiff"]}`, "游戏侵权"},
		{`{"fields":[],"questions":["caseType"]}`, fact},
	} {
		n.llm.doer = npResponseDoer(200, npCompletion(tc.content), nil)
		status, out := npCall(t, r, token, "POST", npPreviewPath, body)
		data := npData(t, status, out)
		want := []interface{}{
			map[string]interface{}{"key": "title", "value": tc.title, "quote": tc.title},
			map[string]interface{}{"key": "description", "value": fact, "quote": fact},
		}
		for index, row := range want {
			if index == 1 || tc.title == fact {
				row.(map[string]interface{})["origin"] = "statement_excerpt"
				row.(map[string]interface{})["statement_number"] = float64(1)
			}
		}
		questions := []interface{}{npIntakeQuestions["caseType"], npIntakeQuestions["title"]}
		if !reflect.DeepEqual(data["fields"], want) || !reflect.DeepEqual(data["questions"], questions) {
			t.Fatalf("unexpected preview %v", data)
		}
	}
	for _, content := range []string{
		`{"fields":[{"key":"title","value":"游戏侵权","quote":"游戏侵权"},{"key":"plaintiff","value":"\u0073ynthetic-test-key-7429","quote":"无依据"}],"questions":[]}`,
		`{"fields":[],"questions":["\u0073ynthetic-test-key-7429"]}`,
	} {
		n.llm.doer = npResponseDoer(200, npCompletion(content), nil)
		status, out := npCall(t, r, token, "POST", npPreviewPath, body)
		npRequireSettingsError(t, status, out, 502, "LLM_SENSITIVE_CONTENT_REJECTED")
	}
}

func TestNPIntakePreviewFencedSixFieldSupplement(t *testing.T) {
	statements := []string{"游戏侵权咨询", "案件类型为知识产权，业务领域为争议解决，子领域为商事诉讼，诉讼地为广州，争议发生于2026年5月1日，案源为律师转介。"}
	want := []npPreviewField{
		{"caseType", "intellectual", "案件类型为知识产权"}, {"businessArea", "争议解决", "业务领域为争议解决"},
		{"subArea", "商事诉讼", "商事诉讼"}, {"jurisdiction", "广州", "诉讼地为广州"},
		{"disputeDate", "2026-05-01", "争议发生于2026年5月1日"}, {"sourceChannel", "律师转介", "案源为律师转介。"},
	}
	fields := append([]npPreviewField{{"title", "杜撰", "未出现的原话"}}, want...)
	raw, err := json.Marshal(npIntakePreview{fields, []string{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{string(raw), "```json\n" + string(raw) + "\n```", " \r\n```JSON\r\n" + string(raw) + "\r\n```\r\n", "```\n" + string(raw) + "\n```"} {
		got, e := parseNPIntakePreview(content, statements, npSyntheticAPIKey)
		if e != nil || !reflect.DeepEqual(got.Fields, want) {
			t.Fatalf("six-field supplement: %v, %v", got, e)
		}
	}
	example, e := parseNPIntakePreview(npExamplePreview, []string{npExampleStatement}, npSyntheticAPIKey)
	if e != nil || len(example.Fields) != 4 || !reflect.DeepEqual(example.Questions, []string{npIntakeQuestions["disputeDate"]}) {
		t.Fatal("prompt example does not satisfy the validator")
	}
}

func TestNPIntakePreviewContentFreeDiagnostics(t *testing.T) {
	fenced := "```json\n{\"fields\":[],\"questions\":[]}\n```"
	for _, tc := range []struct{ name, providerBody, category string }{
		{"before", npCompletion("private_marker\n" + fenced), "format"}, {"after", npCompletion(fenced + "\nprivate_marker"), "format"},
		{"two fences", npCompletion(fenced + "\n" + fenced), "format"}, {"wrong fence", npCompletion(strings.Replace(fenced, "json", "js", 1)), "format"},
		{"incomplete", npCompletion(strings.TrimSuffix(fenced, "```")), "format"},
		{"trailing json", npCompletion(`{"fields":[],"questions":[]} {}`), "format"},
		{"duplicate", npCompletion(`{"fields":[],"fields":[],"questions":[]}`), "format"},
		{"missing", npCompletion(`{"fields":[]}`), "shape"}, {"extra", npCompletion(`{"fields":[],"questions":[],"private_marker":true}`), "shape"},
		{"case alias", npCompletion(`{"Fields":[],"questions":[]}`), "shape"}, {"non-array", npCompletion(`{"fields":{},"questions":[]}`), "shape"},
		{"null", npCompletion("null"), "shape"}, {"bad item", npCompletion(`{"fields":[null],"questions":[]}`), "shape"},
		{"outer json", "private_marker", "envelope"}, {"outer choices", `{"choices":[]}`, "envelope"}, {"missing message", `{"choices":[{"finish_reason":"stop"}]}`, "envelope"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, r, token, version := npChatFixture(t)
			r.POST(npPreviewPath, n.IntakePreview)
			n.llm.doer = npResponseDoer(200, tc.providerBody, nil)
			status, out := npCall(t, r, token, "POST", npPreviewPath, gin.H{"saved_model_version": version, "statements": []string{"private_marker"}})
			npRequireSettingsError(t, status, out, 502, "LLM_RESPONSE_INVALID")
			detail := out["error"].(map[string]interface{})
			wantSize := 3
			if tc.category == "shape" {
				wantSize++
				wantReason := map[string]string{"missing": "rows_unusable", "extra": "rows_unusable", "case alias": "fields_missing", "non-array": "rows_unusable", "null": "object_expected", "bad item": "rows_unusable"}[tc.name]
				if detail["shape_reason"] != wantReason {
					t.Fatalf("unexpected shape reason %v", detail)
				}
			}
			if detail["category"] != tc.category || len(detail) != wantSize || strings.Contains(detail["message"].(string), "private_marker") {
				t.Fatalf("unexpected diagnostic %v", detail)
			}
		})
	}
}

func TestNPIntakePreviewDisputeDateAndCorrections(t *testing.T) {
	const old = "2026年5月1日"
	const next = "2026年5月2日"
	day := npPreviewField{"disputeDate", "2026-05-01", "争议发生于" + old}
	oldPlace := npPreviewField{"jurisdiction", "广州", "广州"}
	for _, tc := range []struct {
		name         string
		statements   []string
		fields, want []npPreviewField
		question     string
	}{
		{"signing day", []string{old + "签约，争议日期未定"}, []npPreviewField{{"disputeDate", "2026-05-01", old + "签约"}}, nil, ""},
		{"quote spans unrelated clauses", []string{old + "签约，后发生争议"}, []npPreviewField{{"disputeDate", "2026-05-01", old + "签约，后发生争议"}}, nil, ""},
		{"quote excludes negation", []string{"并非争议发生于" + old}, []npPreviewField{day}, nil, ""},
		{"uncertain question", []string{day.Quote + "？"}, []npPreviewField{day}, nil, ""},
		{"unlabelled correction", []string{"诉讼地为广州", "更正为深圳"}, []npPreviewField{oldPlace}, nil, "jurisdiction"},
		{"pending later", []string{day.Quote, "补充：争议日期未定"}, []npPreviewField{day}, nil, "disputeDate"},
		{"corrected date", []string{day.Quote, "争议日期改为" + next}, []npPreviewField{day, {"disputeDate", "2026-05-02", "争议日期改为" + next}}, []npPreviewField{{"disputeDate", "2026-05-02", "争议日期改为" + next}}, ""},
		{"corrected place", []string{"诉讼地为广州", "诉讼地从广州改为深圳"}, []npPreviewField{oldPlace, {"jurisdiction", "深圳", "诉讼地从广州改为深圳"}}, []npPreviewField{{"jurisdiction", "深圳", "诉讼地从广州改为深圳"}}, ""},
		{"place pending", []string{"诉讼地为广州", "更正：诉讼地待定"}, []npPreviewField{oldPlace}, nil, "jurisdiction"},
		{"title pending", []string{"游戏侵权，案名待定"}, []npPreviewField{{"title", "游戏侵权", "游戏侵权"}}, nil, "title"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(npIntakePreview{tc.fields, []string{}})
			if err != nil {
				t.Fatal(err)
			}
			got, e := parseNPIntakePreview(string(raw), tc.statements, npSyntheticAPIKey)
			if e != nil {
				t.Fatal(e)
			}
			var fields []npPreviewField
			for _, f := range got.Fields {
				if f.Key == tc.fields[0].Key {
					fields = append(fields, f)
				}
			}
			if !reflect.DeepEqual(tc.want, fields) {
				t.Fatalf("unexpected fields %v", got.Fields)
			}
			if tc.question != "" && !slices.Contains(got.Questions, npIntakeQuestions[tc.question]) {
				t.Fatalf("missing confirmation in %v", got.Questions)
			}
		})
	}
}

func TestNPIntakePreviewRepresentationAnswerAndCorrection(t *testing.T) {
	const title = "虚构甲社与虚构乙社合同纠纷"
	const facts = "约定交货后仍未付款"
	original := "案名是" + title + "，" + facts + "，诉讼地为广州。"
	statements := []string{original, "我方代表虚构甲社", "更正：我方代表虚构乙社，不是虚构甲社；诉讼地改为深圳。"}
	model := npIntakePreview{Fields: []npPreviewField{
		{"title", "虚构甲社", "虚构甲社"}, {"description", "我方代表虚构甲社", "我方代表虚构甲社"},
		{"title", title, "案名是" + title}, {"description", facts, facts},
		{"jurisdiction", "广州", "诉讼地为广州"}, {"jurisdiction", "深圳", "诉讼地改为深圳"},
		{"clientId", "虚构甲社", "虚构甲社"}, {"opponent", "虚构乙社", "虚构乙社"}, {"representationNote", "我方代表虚构甲社", "我方代表虚构甲社"},
	}, Questions: []string{}}
	content, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		turns int
		place string
	}{{2, "广州"}, {3, "深圳"}} {
		preview, e, _ := readNPIntakePreview(string(content), statements[:tc.turns], npSyntheticAPIKey)
		want := []npPreviewField{{"title", title, "案名是" + title}, {"description", facts, facts}, {"jurisdiction", tc.place, "诉讼地为广州"}}
		if tc.turns == 3 {
			want[2].Quote = "诉讼地改为深圳"
		}
		if e != nil || !reflect.DeepEqual(preview.Fields, want) {
			t.Fatalf("turn %d: fields %v, error %v", tc.turns, preview.Fields, e)
		}
	}
}

func TestNPIntakePreviewRepresentationAlone(t *testing.T) {
	const reply = "我代表虚构劳动争议研究社"
	for _, content := range []string{
		`{"fields":[{"key":"title","value":"我代表虚构劳动争议研究社","quote":"我代表虚构劳动争议研究社"}],"questions":["description"]}`,
		`{"fields":{"description":{"value":"虚构劳动争议研究社","quote":"我代表虚构劳动争议研究社"}}}`,
	} {
		got, e, reason := readNPIntakePreview(content, []string{reply}, npSyntheticAPIKey)
		if len(got.Fields) != 0 || (e == nil && len(got.Questions) == 0) || (e != nil && reason != npNoVerifiedFields) {
			t.Fatalf("unsafe representation-only result %v %v %v", got, e, reason)
		}
	}
}

func TestNPIntakePreviewGuidedShortAnswers(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	statements := []string{"虚构甲杉社诉虚构乙沙社游戏侵权。", "甲杉社", "虚构星港", "2026-05-01"}
	prompts := []string{"", npRepresentationQuestion, npIntakeQuestions["jurisdiction"], npIntakeQuestions["disputeDate"]}
	content := `{"fields":[{"key":"description","value":"甲杉社","quote":"甲杉社"},{"key":"title","value":"虚构星港","quote":"虚构星港"},{"key":"clientId","value":"甲杉社","quote":"甲杉社"},{"key":"jurisdiction","value":"诉讼地","quote":"诉讼地是否已经确定？"},{"key":"jurisdiction","value":"虚构星港","quote":"虚构星港"},{"key":"disputeDate","value":"2026-05-01","quote":"2026-05-01"}],"questions":[]}`
	n.llm.doer = npDoerFunc(func(req *http.Request) (*http.Response, error) {
		var sent npChatRequest
		if err := json.NewDecoder(req.Body).Decode(&sent); err != nil {
			t.Fatal(err)
		}
		want := []npChatMessage{{"system", npPreviewPrompt()}, {"user", statements[0]}}
		for i := 1; i < len(statements); i++ {
			want = append(want, npChatMessage{"assistant", prompts[i]}, npChatMessage{"user", statements[i]})
		}
		if !reflect.DeepEqual(sent.Messages, want) {
			t.Fatal("provider lost question/answer pairing")
		}
		return npResponseDoer(200, npCompletion(content), nil).Do(req)
	})
	status, out := npCall(t, r, token, "POST", npPreviewPath, gin.H{"saved_model_version": version, "statements": statements, "prompts": prompts})
	fields := npData(t, status, out)["fields"]
	want := []interface{}{map[string]interface{}{"key": "jurisdiction", "value": "虚构星港", "quote": "虚构星港"}, map[string]interface{}{"key": "disputeDate", "value": "2026-05-01", "quote": "2026-05-01"}}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("unexpected guided fields %v", fields)
	}
}

func TestNPIntakePreviewGuidedCorrectionAndAbstention(t *testing.T) {
	const day = `{"key":"disputeDate","value":"2026-05-01","quote":"2026-05-01"}`
	const place = `{"key":"jurisdiction","value":"虚构星港","quote":"虚构星港"}`
	for _, tc := range []struct {
		name                string
		statements, prompts []string
		rows                string
		want                []npPreviewField
	}{
		{"revised place", []string{"虚构星港", "更正：诉讼地改为虚构云港"}, []string{npIntakeQuestions["jurisdiction"], npSupplementQuestion}, place + `,{"key":"jurisdiction","value":"虚构云港","quote":"诉讼地改为虚构云港"}`, []npPreviewField{{"jurisdiction", "虚构云港", "诉讼地改为虚构云港"}}},
		{"revised day", []string{"2026-05-01", "2026-05-02"}, []string{npIntakeQuestions["disputeDate"], npIntakeQuestions["disputeDate"]}, day + `,{"key":"disputeDate","value":"2026-05-02","quote":"2026-05-02"}`, []npPreviewField{{"disputeDate", "2026-05-02", "2026-05-02"}}},
		{"withdrawn day", []string{"2026-05-01", "争议日期未定"}, []string{npIntakeQuestions["disputeDate"], npSupplementQuestion}, day, nil},
		{"ambiguous location", []string{"已确定"}, []string{npIntakeQuestions["jurisdiction"]}, `{"key":"jurisdiction","value":"已确定","quote":"已确定"}`, nil},
		{"signing day", []string{"2026-05-01签约"}, []string{npIntakeQuestions["disputeDate"]}, day, nil},
		{"role only", []string{"甲杉社"}, []string{npRepresentationQuestion}, `{"key":"clientId","value":"甲杉社","quote":"甲杉社"},{"key":"title","value":"甲杉社","quote":"甲杉社"}`, nil},
		{"question as quote", []string{"不知道"}, []string{npIntakeQuestions["jurisdiction"]}, `{"key":"jurisdiction","value":"诉讼地","quote":"诉讼地是否已经确定？"}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, e, reason := readNPIntakePreview(`{"fields":[`+tc.rows+`],"questions":null}`, tc.statements, npSyntheticAPIKey, tc.prompts...)
			if tc.want == nil {
				if e != npPreviewShape || reason != npNoVerifiedFields || len(got.Fields) != 0 {
					t.Fatalf("accepted unsupported answer %v", got)
				}
				return
			}
			if e != nil || !reflect.DeepEqual(got.Fields, tc.want) {
				t.Fatalf("unexpected fields %v, error %v", got.Fields, e)
			}
		})
	}
}

func TestNPIntakePreviewGuidedRepresentationRetainsFirstExcerpt(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	const first = "虚构甲杉社诉虚构乙沙社游戏侵权。"
	body := gin.H{"saved_model_version": version, "statements": []string{first, "我方代表虚构甲杉社（原告）。"}, "prompts": []string{"", npRepresentationQuestion}}
	for _, content := range []string{
		`{"fields":[{"key":"title","value":"游戏侵权","quote":"游戏侵权"}],"questions":[]}`,
		`{"fields":{"title":{"value":"游戏侵权","quote":"游戏侵权"}}}`,
		`{"fields":[],"questions":["caseType"]}`,
	} {
		n.llm.doer = npResponseDoer(200, npCompletion(content), nil)
		status, out := npCall(t, r, token, "POST", npPreviewPath, body)
		fields := npData(t, status, out)["fields"].([]interface{})
		want := map[string]interface{}{"key": "description", "value": first, "quote": first, "origin": "statement_excerpt", "statement_number": float64(1)}
		if len(fields) != 2 || !reflect.DeepEqual(fields[1], want) {
			t.Fatalf("missing attributed case summary: %v", fields)
		}
	}
}

func TestNPIntakePreviewGuidedExcerptCannotRescueInvalidResponse(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	const first = "虚构甲杉社诉虚构乙沙社游戏侵权。"
	body := gin.H{"saved_model_version": version, "statements": []string{first, "我方代表虚构甲杉社（原告）。"}, "prompts": []string{"", npRepresentationQuestion}}
	for _, bad := range []string{`{"fields":[{"key":"title","value":"虚构甲杉社","quote":"虚构甲杉社"}],"questions":["caseType"]}`, `not JSON`, `{"fields":[],"questions":[]}`, `{"fields":{"title":{"value":"虚构甲杉社","quote":"虚构甲杉社"}}}`} {
		n.llm.doer = npResponseDoer(200, npCompletion(bad), nil)
		status, out := npCall(t, r, token, "POST", npPreviewPath, body)
		npRequireSettingsError(t, status, out, 502, "LLM_RESPONSE_INVALID")
	}
}

func TestNPIntakePreviewRejectsInvalidPrompts(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	n.llm.doer = npDoerFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid prompts reached provider")
		return nil, nil
	})
	for _, prompts := range []any{nil, "bad", []string{}, []string{"", ""}, []any{nil}, []string{"未知问题"}} {
		status, out := npCall(t, r, token, "POST", npPreviewPath, gin.H{"saved_model_version": version, "statements": []string{"原话"}, "prompts": prompts})
		npRequireSettingsError(t, status, out, 400, "INVALID_REQUEST")
	}
}

func TestNPIntakePreviewGuidedCrossFieldReply(t *testing.T) {
	const original = "案件名称为旧案名，诉讼地为原港。"
	oldTitle := npPreviewField{"title", "旧案名", "案件名称为旧案名"}
	oldPlace := npPreviewField{"jurisdiction", "原港", "诉讼地为原港"}
	newTitle := npPreviewField{"title", "新案名", "案件名称改为新案名"}
	for _, tc := range []struct {
		name, reply      string
		candidates, want []npPreviewField
	}{
		{"explicit correction", "案件名称改为新案名", []npPreviewField{oldTitle, oldPlace, {"jurisdiction", "新案名", "案件名称改为新案名"}, newTitle}, []npPreviewField{oldPlace, newTitle}},
		{"explicit statement", "业务领域：争议解决。", []npPreviewField{oldPlace, {"jurisdiction", "业务领域：争议解决。", "业务领域：争议解决。"}, {"businessArea", "争议解决", "业务领域：争议解决。"}}, []npPreviewField{oldPlace, {"businessArea", "争议解决", "业务领域：争议解决。"}}},
		{"bare answer", "虚构案名港", []npPreviewField{{"title", "虚构案名港", "虚构案名港"}, oldTitle, oldPlace, {"jurisdiction", "虚构案名港", "虚构案名港"}}, []npPreviewField{oldTitle, {"jurisdiction", "虚构案名港", "虚构案名港"}}},
		{"mixed reply", "虚构星港；案件名称改为新案名。", []npPreviewField{oldTitle, oldPlace, {"jurisdiction", "虚构星港", "虚构星港"}, newTitle}, []npPreviewField{{"jurisdiction", "虚构星港", "虚构星港"}, newTitle}},
		{"dated statement", "争议发生日为2026年5月1日", []npPreviewField{oldPlace, {"disputeDate", "2026-05-01", "争议发生日为2026年5月1日"}}, []npPreviewField{oldPlace, {"disputeDate", "2026-05-01", "争议发生日为2026年5月1日"}}},
		{"withdraw title", "案件名称待定", []npPreviewField{oldTitle, oldPlace, {"jurisdiction", "案件名称待定", "案件名称待定"}}, []npPreviewField{oldPlace}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(npIntakePreview{Fields: tc.candidates, Questions: []string{}})
			if err != nil {
				t.Fatal(err)
			}
			result, e, _ := readNPIntakePreview(string(raw), []string{original, tc.reply}, npSyntheticAPIKey, "", npIntakeQuestions["jurisdiction"])
			if e != nil || !reflect.DeepEqual(result.Fields, tc.want) {
				t.Fatalf("fields=%v error=%v", result.Fields, e)
			}
		})
	}
}
