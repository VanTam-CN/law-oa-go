package handlers

import (
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestNPPreviewAdapterKeepsOnlyVerifiedFields(t *testing.T) {
	statements := []string{"案名是游戏侵权，2026年5月1日签约。", "业务领域为争议解决。争议日期未定。"}
	const title = `{"key":"title","value":"游戏侵权","quote":"案名是游戏侵权"}`
	const area = `{"key":"businessArea","value":"争议解决","quote":"业务领域为争议解决"}`
	want := []npPreviewField{{"title", "游戏侵权", "案名是游戏侵权"}, {"businessArea", "争议解决", "业务领域为争议解决"}}
	for _, tc := range []struct {
		name, response string
		want           []npPreviewField
	}{
		{"missing questions", `{"fields":[` + title + `,` + area + `]}`, want},
		{"null questions", `{"fields":[` + title + `,` + area + `],"questions":null}`, want},
		{"extra markers", `{"fields":[` + title + `,` + area + `],"questions":{"likely":true},"score":0.8}`, want},
		{"partial rows", `{"fields":[null,{"key":"title","quote":"游戏侵权"},` + title + `,{"key":"jurisdiction","value":"深圳","quote":"未出现"},` + area + `,{"key":"disputeDate","value":"2026-05-01","quote":"2026年5月1日签约"}],"questions":[false,null,"sourceChannel"]}`, want},
		{"keyed rows", `{"fields":{"businessArea":{"value":"争议解决","quote":"业务领域为争议解决","selected":true},"parties":{"value":"任意","quote":"任意"},"title":{"value":"游戏侵权","quote":"案名是游戏侵权"},"description":{"key":"title","value":"游戏侵权","quote":"案名是游戏侵权"}}}`, []npPreviewField{want[1], want[0]}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, e := parseNPIntakePreview(tc.response, statements, npSyntheticAPIKey); e != npPreviewShape {
				t.Fatal("strict path unexpectedly accepted adapter case")
			}
			got, e, reason := readNPIntakePreview(tc.response, statements, npSyntheticAPIKey)
			if e != nil || reason != "" || !reflect.DeepEqual(got.Fields, tc.want) {
				t.Fatalf("unexpected result %#v, error %v, reason %s", got, e, reason)
			}
		})
	}
}

func TestNPPreviewAdapterRequiresModelEvidence(t *testing.T) {
	// This input qualifies for a local matter excerpt. It cannot validate an incompatible model response.
	statements := []string{"游戏侵权纠纷", "诉讼地为广州", "诉讼地改为深圳"}
	for _, tc := range []struct {
		name, response string
		reason         npShapeReason
	}{
		{"no fields", `{"title":{"value":"游戏侵权","quote":"游戏侵权"}}`, npFieldsMissing},
		{"scalar", `{"fields":"游戏侵权"}`, npFieldsWrongType},
		{"top array", `[]`, npObjectExpected},
		{"no row", `{"fields":[],"questions":null}`, npRowsUnusable},
		{"missing quote", `{"fields":{"title":{"value":"游戏侵权"}}}`, npRowsUnusable},
		{"aliases", `{"fields":{"案件名称":{"value":"游戏侵权","quote":"游戏侵权"}}}`, npRowsUnusable},
		{"conflicting key", `{"fields":{"title":{"key":"description","value":"游戏侵权","quote":"游戏侵权"}}}`, npRowsUnusable},
		{"unknown object key", `{"fields":{"title":{"key":[],"value":"游戏侵权","quote":"游戏侵权"}}}`, npRowsUnusable},
		{"question alone cannot rescue", `{"fields":[null],"questions":["title"]}`, npRowsUnusable},
		{"not in source", `{"fields":{"title":{"value":"未出现","quote":"未出现"}}}`, npNoVerifiedFields},
		{"stale", `{"fields":{"jurisdiction":{"value":"广州","quote":"诉讼地为广州"}}}`, npNoVerifiedFields},
		{"canonical but useless", `{"fields":[],"questions":[]}`, npNoVerifiedFields},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, e, reason := readNPIntakePreview(tc.response, statements, npSyntheticAPIKey)
			if e != npPreviewShape || reason != tc.reason || len(got.Fields) != 0 {
				t.Fatalf("result %#v, error %v, reason %s", got, e, reason)
			}
		})
	}
	got, e, reason := readNPIntakePreview(`{"fields":{"title":{"value":"未出现","quote":"未出现"}}}`, statements[:1], npSyntheticAPIKey)
	if e != npPreviewShape || reason != npNoVerifiedFields || len(got.Fields) != 0 {
		t.Fatal("local excerpt passed as model evidence")
	}
}

func TestNPPreviewAdapterEndpointAndSecrets(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	call := func(content string) (int, map[string]interface{}) {
		n.llm.doer = npResponseDoer(200, npCompletion(content), nil)
		return npCall(t, r, token, "POST", npPreviewPath, gin.H{"saved_model_version": version, "statements": []string{"案名是游戏侵权"}})
	}
	const fields = `"fields":{"title":{"value":"游戏侵权","quote":"案名是游戏侵权"}}`
	status, out := call("{" + fields + "}")
	data := npData(t, status, out)
	if len(data["fields"].([]interface{})) != 1 {
		t.Fatal("compatible response lost its field or added a local excerpt")
	}
	for _, extra := range []string{`"meta":[{"ignored":"\u0073ynthetic-test-key-7429"}]`, `"\u0073ynthetic-test-key-7429":null`, `"questions":[false,"\u0073ynthetic-test-key-7429"]`} {
		status, out = call("{" + fields + "," + extra + "}")
		npRequireSettingsError(t, status, out, 502, "LLM_SENSITIVE_CONTENT_REJECTED")
	}
	status, out = call("{" + fields + "," + fields + "}")
	npRequireSettingsError(t, status, out, 502, "LLM_RESPONSE_INVALID")
	if out["error"].(map[string]interface{})["category"] != "format" {
		t.Fatal("invalid JSON reached adapter")
	}
}

func TestNPPreviewAdapterTwoRoundSupplement(t *testing.T) {
	n, r, token, version := npChatFixture(t)
	r.POST(npPreviewPath, n.IntakePreview)
	const first = "案名是游戏侵权咨询"
	const supplement = "案件类型为知识产权，业务领域为争议解决，子领域为商事诉讼，诉讼地为广州，争议发生于2026年5月1日，案源为律师转介。"
	call := func(statements []string, response string) map[string]interface{} {
		t.Helper()
		n.llm.doer = npResponseDoer(200, npCompletion(response), nil)
		status, out := npCall(t, r, token, "POST", npPreviewPath, gin.H{"saved_model_version": version, "statements": statements})
		return npData(t, status, out)
	}
	call([]string{first}, `{"fields":[{"key":"title","value":"游戏侵权咨询","quote":"案名是游戏侵权咨询"}],"questions":[]}`)
	second := call([]string{first, supplement}, `{"fields":{
		"title":{"value":"游戏侵权咨询","quote":"案名是游戏侵权咨询"},
		"caseType":{"value":"intellectual","quote":"案件类型为知识产权"},
		"businessArea":{"value":"争议解决","quote":"业务领域为争议解决"},
		"subArea":{"value":"商事诉讼","quote":"子领域为商事诉讼"},
		"jurisdiction":{"value":"广州","quote":"诉讼地为广州"},
		"disputeDate":{"value":"2026-05-01","quote":"争议发生于2026年5月1日"},
		"sourceChannel":{"value":"律师转介","quote":"案源为律师转介"},
		"description":{"value":"无证据的摘要"}}, "questions":null, "complete":true}`)
	got := map[string]string{}
	for _, f := range second["fields"].([]interface{}) {
		row := f.(map[string]interface{})
		got[row["key"].(string)] = row["value"].(string)
	}
	want := map[string]string{"title": "游戏侵权咨询", "caseType": "intellectual", "businessArea": "争议解决", "subArea": "商事诉讼", "jurisdiction": "广州", "disputeDate": "2026-05-01", "sourceChannel": "律师转介"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected second-round fields %v", got)
	}
}
