package handlers

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"law-oa-go/internal/models"
)

func reviewedEntry(value, quote string) map[string]any {
	return map[string]any{"value": value, "quote": quote, "sources": []int{1, 8}}
}

func TestReviewedSourcesValidateShape(t *testing.T) {
	for _, test := range []struct {
		raw   string
		valid bool
	}{
		{`{"value":" A ","quote":"Q","sources":[1,8]}`, true},
		{`{"value":"A","quote":"Q","sources":[1]}`, false},
		{`{"value":" A ","quote":" ","sources":[1]}`, false},
		{`{"value":" A ","quote":"Q","sources":[]}`, false},
		{`{"value":" A ","quote":"Q","sources":[0]}`, false},
		{`{"value":" A ","quote":"Q","sources":[9]}`, false},
		{`{"value":" A ","quote":"Q","sources":[2,2]}`, false},
		{`{"value":" A ","quote":"Q","sources":[1.5]}`, false},
		{`{"value":" A ","quote":"Q","sources":["1"]}`, false},
		{`{"value":" A ","quote":"Q","sources":[1],"model":true}`, false},
	} {
		entry, err := decodeIntakeMetadata(test.raw)
		if err != nil || validReviewedSource(entry, " A ") != test.valid {
			t.Fatalf("unexpected validation for %s", test.raw)
		}
	}
}

func TestReviewedSourcesRedactRawMetadataAndSnapshots(t *testing.T) {
	raw := `{"intake_reviewed_sources":{"description":{"quote":"PRIVATE_QUOTE"}},"n":9007199254740993}`
	embedded := map[string]any{"history": []any{raw}}
	wire, err := json.Marshal(embedded)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"lawyer", "conflict_officer", "director"} {
		approval := projectApprovalForViewer(&models.ApprovalRequest{Metadata: string(wire)}, role)
		for _, v := range []any{approval.Metadata, projectApprovalSnapshotForViewer(embedded, role), projectApprovalSnapshotForViewer(string(wire), role), redactAggregateMetadataValue([]byte(raw)), redactAggregateMetadataValue(embedded)} {
			if s := fmt.Sprint(v); strings.Contains(s, "PRIVATE_QUOTE") {
				t.Fatalf("leaked reviewed source for %s", role)
			}
		}
	}
	if got := fmt.Sprint(projectApprovalSnapshotForViewer(string(wire), "director")); !strings.Contains(got, "9007199254740993") {
		t.Fatal("changed unrelated snapshot number")
	}
}

func TestNPPostgresReviewedSourcesNativeLifecycle(t *testing.T) {
	f := npPostgresFixture(t)
	const base = "/api/v1/case-intakes"
	request := func(method, path, key string, body any, want int) map[string]any {
		t.Helper()
		code, out := f.request(t, method, path, key, body)
		if code != want {
			t.Fatalf("%s %s: %d want %d: %v", method, path, code, want, out)
		}
		return out
	}
	hidden := func(out map[string]any) {
		t.Helper()
		s := fmt.Sprint(out)
		if strings.Contains(s, "PRIVATE_") || strings.Contains(s, intakeReviewedSourcesKey) || strings.Contains(s, "reviewed_sources:") {
			t.Fatal("source escaped detail projection")
		}
	}
	patch := map[string]any{"description": reviewedEntry("摘要", "PRIVATE_D"), "representationNote": reviewedEntry("我方", "PRIVATE_R"), "disputeDate": reviewedEntry("2026-06-02", "PRIVATE_T")}
	body := map[string]any{"title": "虚构核对来源", "description": "摘要", "metadata": map[string]any{"representation_note": "我方", "dispute_date": "2026-06-02"}, "reviewed_sources": patch}
	key := uuid.NewString()
	if !f.db.Migrator().HasColumn("case_intakes", "idempotency_key") {
		request("POST", base, key, body, 503)
		key = ""
	}
	created := request("POST", base, key, body, 201)
	hidden(created)
	row := npData2(t, created["data"], "created")
	path := base + "/" + npString(t, row["id"], "id")
	revision := npString(t, row["revision"], "revision")
	detail := func() map[string]any { return npData2(t, request("GET", path, "", nil, 200)["data"], "detail") }
	sources := func() map[string]any {
		t.Helper()
		d := detail()
		hidden(npData2(t, d["intake"], "nested row"))
		m, _ := d["reviewed_sources"].(map[string]any)
		return m
	}
	if len(sources()) != 3 {
		t.Fatal("create did not persist three sources")
	}
	if key != "" {
		replay := request("POST", base, key, map[string]any{"reviewed_sources": map[string]any{"description": nil}}, 200)
		hidden(replay)
		if rr := npData2(t, replay["data"], "replay"); rr["id"] != row["id"] || rr["revision"] != revision || rr["idempotent_replay"] != true || len(sources()) != 3 {
			t.Fatal("replay rewrote sources")
		}
	}
	hidden(request("GET", "/api/v1/cases/intake-workbench/"+row["id"].(string), "", nil, 200))
	hidden(request("GET", base, "", nil, 200))
	update := func(b map[string]any, want int) {
		t.Helper()
		b["expected_revision"] = revision
		out := request("PUT", path, "", b, want)
		hidden(out)
		if want == 200 {
			revision = npString(t, npData2(t, out["data"], "updated")["revision"], "revision")
		}
	}
	update(map[string]any{"description": "改动", "reviewed_sources": map[string]any{"description": reviewedEntry("摘要", "PRIVATE_WRONG")}}, 400)
	update(map[string]any{"reviewed_sources": map[string]any{"other": nil}}, 400)
	update(map[string]any{"reviewed_sources": nil}, 400)
	for _, v := range []any{map[string]any{intakeReviewedSourcesKey: patch}, jsonStringValue(map[string]any{intakeReviewedSourcesKey: patch})} {
		update(map[string]any{"metadata": v}, 400)
		request("POST", base, "", map[string]any{"metadata": v}, 400)
	}
	if detail()["revision"] != revision || len(sources()) != 3 {
		t.Fatal("rejected input changed draft")
	}
	update(map[string]any{"title": "改标题"}, 200)
	if len(sources()) != 3 {
		t.Fatal("omitted patch lost sources")
	}
	old := revision
	update(map[string]any{"reviewed_sources": map[string]any{"description": reviewedEntry("摘要", "PRIVATE_NEW")}}, 200)
	if m := sources(); len(m) != 3 || npData2(t, m["description"], "entry")["quote"] != "PRIVATE_NEW" {
		t.Fatal("single field replacement failed")
	}
	request("PUT", path, "", map[string]any{"expected_revision": old, "reviewed_sources": map[string]any{"description": nil}}, 409)
	update(map[string]any{"description": "新摘要", "metadata": map[string]any{"dispute_date": "2026-06-03"}}, 200)
	update(map[string]any{"description": "摘要", "metadata": map[string]any{"dispute_date": "2026-06-02"}}, 200)
	if m := sources(); len(m) != 1 || m["representationNote"] == nil {
		t.Fatal("stale source revived or sibling lost")
	}
	update(map[string]any{"reviewed_sources": map[string]any{"representationNote": nil}}, 200)
	if len(sources()) != 0 {
		t.Fatal("tombstone failed")
	}
	update(map[string]any{"reviewed_sources": patch}, 200)
	for _, account := range []map[string]any{{"role": "admin"}, {"role": "lawyer", "status": "inactive"}} {
		if err := f.db.Table("users").Where("id=?", f.owner).Updates(account).Error; err != nil {
			t.Fatal(err)
		}
		hidden(request("GET", path, "", nil, 200))
		update(map[string]any{"reviewed_sources": patch}, 403)
		request("POST", base, "", body, 403)
		request("POST", base, key, body, 403)
	}
	if err := f.db.Table("users").Where("id=?", f.owner).Updates(map[string]any{"role": "lawyer", "status": "active"}).Error; err != nil {
		t.Fatal(err)
	}
	if detail()["revision"] != revision || len(sources()) != 3 {
		t.Fatal("denied actor changed state")
	}
	if err := f.db.Table("case_intakes").Where("id=?", row["id"]).Updates(map[string]any{"created_by": "99999", "status": "assistant_draft"}).Error; err != nil {
		t.Fatal(err)
	}
	hidden(request("GET", path, "", nil, 403))
	update(map[string]any{"reviewed_sources": patch}, 403)
}

func TestNPPostgresReviewedSourcesStrictAndHistory(t *testing.T) {
	f := npPostgresFixture(t)
	path := "/api/v1/case-intakes/" + f.id
	native := func(patch map[string]any, want int) {
		t.Helper()
		patch["expected_revision"] = f.revision
		code, out := f.request(t, "PUT", path, "", patch)
		if code != want {
			t.Fatalf("native %d want %d: %v", code, want, out)
		}
		if code == 200 {
			f.revision = npString(t, npData(t, code, out)["revision"], "revision")
		}
	}
	check := func(wantDescription bool) {
		t.Helper()
		code, out := f.request(t, "GET", path, "", nil)
		m := npData2(t, npData(t, code, out)["reviewed_sources"], "reviewed sources")
		if (m["description"] != nil) != wantDescription || m["representationNote"] == nil {
			t.Fatal("strict update lost sibling or retained invalid source")
		}
	}
	original := "原摘要标记"
	native(map[string]any{"metadata": map[string]any{"representation_note": "律师陈述"}, "reviewed_sources": map[string]any{"description": reviewedEntry(original, "PRIVATE_D"), "representationNote": reviewedEntry("律师陈述", "PRIVATE_R")}}, 200)
	strict := func(text string, selection any) {
		t.Helper()
		code, out := f.request(t, "PUT", path, uuid.NewString(), f.body(text, selection))
		f.revision = npString(t, npData(t, code, out)["revision"], "revision")
	}
	strict(original, nil)
	check(true)
	strict("新摘要", nil)
	check(false)
	strict(original, nil)
	check(false)
	native(map[string]any{"reviewed_sources": map[string]any{"description": reviewedEntry(original, "PRIVATE_D")}}, 200)
	text, selection := f.candidate(t)
	strict(text, selection)
	check(false)
	native(map[string]any{"reviewed_sources": map[string]any{"description": reviewedEntry(text, "PRIVATE_NEW")}}, 409)
	code, out := f.request(t, "GET", path+"/source-snapshots/"+f.revision, "", nil)
	if code != 200 || strings.Contains(fmt.Sprint(out), "PRIVATE_") {
		t.Fatal("NP source snapshot contract changed", code)
	}
	strict(original, nil)
	check(false)
	native(map[string]any{"title": "全量保存"}, 409)
}

func TestReviewedSourcesSQLiteNativeAndRoleBoundary(t *testing.T) {
	h, db := newDraftRevisionDB(t)
	r := newDraftRevisionRouter(h)
	const base = "/api/v1/case-intakes"
	r.POST(base, h.CreateCaseIntake)
	call := func(method, path, role, key string, body map[string]any, want int) map[string]any {
		t.Helper()
		wire, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(string(wire)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", role)
		req.Header.Set("X-Test-User-Id", "7")
		req.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d", method, path, w.Code, want)
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		data, _ := out["data"].(map[string]any)
		if (method != "GET" || role != "lawyer") && strings.Contains(w.Body.String(), "PRIVATE_") {
			t.Fatal("private source in unauthorized projection")
		}
		return data
	}
	body := map[string]any{"title": "测试", "description": "原值", "reviewed_sources": map[string]any{"description": reviewedEntry("原值", "PRIVATE_SQLITE")}}
	call("POST", base, "assistant", "", body, 403)
	call("POST", base, "lawyer", "key-before-column", body, 503)
	if err := db.Exec("ALTER TABLE case_intakes ADD COLUMN idempotency_key TEXT").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE UNIQUE INDEX idx_case_intakes_idempotency_key ON case_intakes(idempotency_key)").Error; err != nil {
		t.Fatal(err)
	}
	row := call("POST", base, "lawyer", "sqlite-create", body, 201)
	if replay := call("POST", base, "lawyer", "sqlite-create", body, 200); replay["id"] != row["id"] || replay["revision"] != row["revision"] {
		t.Fatal("different replay on SQLite")
	}
	path := base + "/" + row["id"].(string)
	detail := call("GET", path, "lawyer", "", nil, 200)
	if !strings.Contains(fmt.Sprint(detail["reviewed_sources"]), "PRIVATE_SQLITE") || strings.Contains(fmt.Sprint(detail["intake"]), "PRIVATE_SQLITE") {
		t.Fatal("SQLite source projection")
	}
	call("GET", path, "director", "", nil, 200)
	call("PUT", path, "director", "", map[string]any{"expected_revision": row["revision"], "reviewed_sources": map[string]any{"description": nil}}, 403)
	call("PUT", path, "lawyer", "", map[string]any{"expected_revision": row["revision"], "description": "改值"}, 200)
	if m := call("GET", path, "lawyer", "", nil, 200); m["reviewed_sources"] != nil {
		t.Fatal("SQLite retained stale quote")
	}
	// A malformed or stale entry in an imported row must not revive on the next save.
	meta := map[string]any{intakeDraftRevisionKey: "old", intakeReviewedSourcesKey: map[string]any{"description": reviewedEntry("原值", "PRIVATE_STALE"), "disputeDate": map[string]any{"value": "bad"}}}
	if err := db.Table("case_intakes").Where("id=?", row["id"]).Update("metadata", jsonStringValue(meta)).Error; err != nil {
		t.Fatal(err)
	}
	if m := call("GET", path, "lawyer", "", nil, 200); m["reviewed_sources"] != nil {
		t.Fatal("invalid stored quote exposed")
	}
	call("PUT", path, "lawyer", "", map[string]any{"description": "原值", "expected_revision": "old"}, 200)
	if m := call("GET", path, "lawyer", "", nil, 200); m["reviewed_sources"] != nil {
		t.Fatal("stale imported quote revived")
	}
	if got := redactAggregateMetadataValue(`"PRIVATE_MALFORMED"`); got != "已脱敏" {
		t.Fatalf("unsafe scalar metadata: %v", got)
	}
}
