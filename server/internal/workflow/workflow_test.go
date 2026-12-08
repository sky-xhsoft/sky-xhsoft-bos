package workflow_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"xh-sky/server/internal/testfixtures"

	"github.com/jackc/pgx/v5/pgxpool"
	"xh-sky/server/internal/app"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/testutil"
	"xh-sky/server/internal/workflow"
)

type fixture struct {
	t            *testing.T
	db           *pgxpool.Pool
	handler      *app.App
	cookie       *http.Cookie
	csrf, prefix string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("D tests require isolated test database")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	if err = store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err = testfixtures.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, db: db, handler: app.New(db), prefix: fmt.Sprintf("Dtest-%d-", time.Now().UnixNano())}
	testfixtures.Attach(f.handler.Workflow)
	f.call("POST", "/login", map[string]any{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")}, "", 200)
	t.Cleanup(func() { db.Close() })
	return f
}
func (f *fixture) send(method, path string, body any, key string) (int, map[string]any) {
	// Definition fixtures are drafts until they pass the normal structure publisher.
	if method == "POST" && strings.HasPrefix(path, "/d/") {
		testutil.PublishMetadata(f.t, f.db)
	}
	if path == "/d/actions" {
		if command, ok := body.(map[string]any); ok && command["table"] == nil {
			command["table"] = testfixtures.Document
		}
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, "/api"+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if f.cookie != nil {
		req.AddCookie(f.cookie)
		req.Header.Set("X-XHSKY-CSRF", f.csrf)
	}
	req.Header.Set("Idempotency-Key", key)
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, req)
	if method != "GET" && response.Code < 300 && (strings.HasPrefix(path, "/data/au_process") || strings.HasPrefix(path, "/data/au_phase")) {
		testutil.PublishMetadata(f.t, f.db)
	}
	var out map[string]any
	if response.Body.Len() > 0 && response.Body.Bytes()[0] == '{' {
		_ = json.Unmarshal(response.Body.Bytes(), &out)
	}
	if path == "/login" && response.Code == 200 {
		f.cookie = response.Result().Cookies()[0]
		f.csrf = out["csrf"].(string)
	}
	return response.Code, out
}
func (f *fixture) call(method, path string, body any, key string, want int) map[string]any {
	f.t.Helper()
	code, out := f.send(method, path, body, key)
	if code != want {
		f.t.Fatalf("%s %s: want %d got %d: %v", method, path, want, code, out)
	}
	return out
}
func (f *fixture) create(table string, values map[string]any) int64 {
	f.t.Helper()
	return int64(f.call("POST", "/data/"+table, values, "", 201)["id"].(float64))
}
func (f *fixture) row(table string, id int64) map[string]any {
	return f.call("GET", fmt.Sprintf("/data/%s/%d", table, id), nil, "", 200)
}
func (f *fixture) process(name string) int64 {
	return f.create("au_process", map[string]any{"name": f.prefix + name, "sys_table_id": 10010})
}
func (f *fixture) phase(pid int64, name string, order int) int64 {
	return f.create("au_phase", map[string]any{"name": f.prefix + name, "au_process_id": pid, "orderno": order, "permit_num": 2})
}
func (f *fixture) template(name string) int64 {
	return f.create("au_process_tpl", map[string]any{
		"name": f.prefix + name, "sys_table_id": 10010, "filterobj": `{"name":"DEMO"}`, "userfilter": `{"ids":[1]}`, "userlink": "ownerid",
	})
}
func (f *fixture) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.db.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}
func TestWorkflowMetadataParity(t *testing.T) {
	snapshot, _ := testutil.InstalledMetadata(t)
	tables := map[string]string{"au_comments": "Q", "au_pi_user": "Q", "au_process": "AMDQ", "au_process_tpl": "AMVQS", "au_phase_user": "AMDQ",
		"au_phase": "AMDQ"}
	original := map[int64]bool{}
	fields := 0
	for _, row := range snapshot["sys_table"] {
		if mask, ok := tables[strings.ToLower(row["name"].(string))]; ok {
			if row["mask"] != mask || row["id"].(float64) < 130000 || row["id"].(float64) >= 140000 {
				t.Fatalf("table mismatch: %v", row)
			}
			delete(tables, strings.ToLower(row["name"].(string)))
		}
	}
	if len(tables) != 0 {
		t.Fatal("missing six entries", tables)
	}
	for _, field := range snapshot["sys_column"] {
		tid := int64(field["sys_table_id"].(float64))
		if tid < 130010 || tid > 130015 {
			continue
		}
		fields++
		src := field["xhsky_source"].(map[string]any)
		if old, ok := src["original_id"].(float64); ok {
			if original[int64(old)] {
				t.Fatal("duplicate source field", old)
			}
			original[int64(old)] = true
			if field["dbname"] != "AU_PHASE_ID" && field["mask"] != src["original_mask"] {
				t.Fatal("unexpected MASK change", field)
			}
		}
		if tid == 130013 && field["dbname"] == "SUCC_ACTION" && field["defaultvalue"] != "W" {
			t.Fatal("template defaults to W")
		}
	}
	if fields != 132 || len(original) != 126 {
		t.Fatalf("source fields lost: %d/%d", fields, len(original))
	}
	for _, id := range []int64{27098, 80918, 15671, 15695} {
		if !original[id] {
			t.Fatalf("source %d lost", id)
		}
	}
}
func TestWorkflowDefinitionsIntegration(t *testing.T) {
	f := setup(t)
	t.Run("WorkflowTableMasksAndCommandIdentity", func(t *testing.T) {
		for _, table := range []string{"au_comments", "au_pi_user"} {
			f.call("POST", "/data/"+table, map[string]any{}, "", 403)
			f.call("PATCH", "/data/"+table+"/1", map[string]any{}, "", 403)
			f.call("DELETE", "/data/"+table+"/1", nil, "", 403)
		}
		f.call("DELETE", "/data/au_process_tpl/1", nil, "", 403)
		for _, key := range []string{"sys_client_id", "ownerid", "status", "version"} {
			f.call("POST", "/data/au_process_tpl", map[string]any{"name": "spoof", "sys_table_id": 10010, key: 7}, "", 422)
		}
		saved := f.csrf
		f.csrf = "wrong"
		f.call("POST", "/d/templates/1/generate", map[string]any{"version": 1}, "x", 403)
		f.csrf = saved
		cookie := f.cookie
		f.cookie = nil
		f.call("GET", "/meta/au_process", nil, "", 401)
		f.cookie = cookie
	})
	t.Run("PhaseValidationAndFixedParentAndRevision", func(t *testing.T) {
		pid := f.process("validation")
		other := f.process("other")
		for _, order := range []int{-1, 0} {
			f.call("POST", "/data/au_phase", map[string]any{"name": f.prefix + "bad", "au_process_id": pid, "orderno": order, "permit_num": 1}, "", 422)
		}
		f.call("POST", fmt.Sprintf("/data/au_phase?parent_table=au_process&parent_id=%d", pid),
			map[string]any{"name": f.prefix + "bad", "au_process_id": other, "orderno": 10, "permit_num": 1}, "", 422)
		phase := f.phase(pid, "phase", 10)
		row := f.row("au_phase", phase)
		if row["reject_num"] != nil || row["version"] != float64(1) {
			t.Fatal("NULL reject/version", row)
		}
		path := fmt.Sprintf("/data/au_phase/%d", phase)
		for _, change := range []map[string]any{
			{"sys_column1_id": 20}, {"sys_column2_id": 20}, {"sys_column3_id": 20},
			{"permit_num": 0}, {"reject_num": 0}, {"waittime": -1}, {"succ_action": "P", "succ_program": "arbitrary.Class"},
			{"au_process_id": other},
		} {
			change["_version"] = 1
			f.call("PATCH", path, change, "", 422)
		}
		f.call("PATCH", path, map[string]any{"name": f.prefix + "changed", "_version": 1}, "", 200)
		f.call("PATCH", path, map[string]any{"name": "lost-update", "_version": 1}, "", 409)
		f.call("POST", "/data/au_phase", map[string]any{"name": f.prefix + "duplicate-order", "au_process_id": pid, "orderno": 10, "permit_num": 1}, "", 409)
		f.call("POST", "/data/au_phase", map[string]any{"name": f.prefix + "changed", "au_process_id": other, "orderno": 20, "permit_num": 1}, "", 409)
		person := f.create("au_phase_user", map[string]any{"au_phase_id": phase, "sys_user_id": 1, "groupid": 1, "userlink": "modifierid"})
		f.call("POST", "/data/au_phase_user", map[string]any{"au_phase_id": phase, "sys_user_id": 1}, "", 409)
		f.call("PATCH", fmt.Sprintf("/data/au_phase_user/%d", person), map[string]any{"au_phase_id": 999, "_version": 1}, "", 422)
		if f.count("select count(*) from au_definition_revision where process_id=$1", pid) != 4 {
			t.Fatal("every mutation must produce a revision")
		}
		if f.count("select tot_phases from au_process where id=$1", pid) != 1 {
			t.Fatal("phase count not synchronized")
		}
	})
	t.Run("ParentAMFailureRollsBackChildAndRulesAreValidated", func(t *testing.T) {
		pid := f.process("parent-am")
		phase := f.phase(pid, "parent-am-phase", 10)
		person := f.create("au_phase_user", map[string]any{"au_phase_id": phase, "groupid": 1})
		if _, err := f.db.Exec(context.Background(), "update au_phase set sys_column1_id=20 where id=$1", phase); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := f.db.Exec(context.Background(), "update au_phase set sys_column1_id=null where id=$1", phase); err != nil {
				t.Error(err)
			}
		}()
		f.call("POST", "/data/au_phase_user", map[string]any{"au_phase_id": phase, "groupid": 1}, "", 422)
		if f.count("select count(*) from au_phase_user where au_phase_id=$1", phase) != 1 {
			t.Fatal("failed parent AM left new child behind")
		}
		f.call("DELETE", fmt.Sprintf("/data/au_phase_user/%d", person), nil, "", 422)
		if f.count("select count(*) from au_phase_user where id=$1", person) != 1 {
			t.Fatal("failed parent AM removed existing child")
		}
		for _, rule := range []string{`{"orderno":{"min":"abc"}}`, `{"name":{"min":1}}`, `{"name":{"ids":[1]}}`, `{"name;drop":1}`} {
			f.call("POST", "/data/au_process", map[string]any{"name": f.prefix + "bad-rule", "sys_table_id": 10010, "filterobj": rule}, "", 422)
		}
		f.call("POST", "/data/au_process_tpl", map[string]any{
			"name": f.prefix + "user-rule", "sys_table_id": 10010, "userfilter": `{"ids":[1]} {"sql":"x"}`,
		}, "", 422)
	})
	t.Run("ChildMutationRequiresParentWrite", func(t *testing.T) {
		pid := f.process("parent-permission")
		if _, err := f.db.Exec(context.Background(), "update xhsky_group_permission set mask='Q' where group_id=1 and table_name='au_process'"); err != nil {
			t.Fatal(err)
		}
		defer func() {
			_, _ = f.db.Exec(context.Background(), "update xhsky_group_permission set mask='AMDQ' where group_id=1 and table_name='au_process'")
		}()
		f.call("POST", "/data/au_phase", map[string]any{
			"name": f.prefix + "cannot-add", "au_process_id": pid, "orderno": 10, "permit_num": 1,
		}, "", 403)
		if f.count("select count(*) from au_phase where au_process_id=$1", pid) != 0 {
			t.Fatal("parent denied but child inserted")
		}
	})
	t.Run("TemplateGeneratedValuesAndRetryAndState", func(t *testing.T) {
		id := f.template("mapping")
		if f.count("select count(*) from au_process where name=$1", f.prefix+"mapping") != 0 {
			t.Fatal("save generated process")
		}
		path := fmt.Sprintf("/d/templates/%d/generate", id)
		result := f.call("POST", path, map[string]any{"version": 1}, f.prefix+"mapping-key", 200)
		again := f.call("POST", path, map[string]any{"version": 1}, f.prefix+"mapping-key", 200)
		if result["processId"] != again["processId"] || result["uiEffect"] != "close-and-refresh" {
			t.Fatal(result, again)
		}
		pid := int64(result["processId"].(float64))
		phaseID := int64(result["phaseIds"].([]any)[0].(float64))
		phase := f.row("au_phase", phaseID)
		for key, want := range map[string]any{"orderno": float64(10), "permit_num": float64(1), "waittime": float64(10),
			"succ_action": "W", "fail_action": "A", "timeout_action": "R", "auto_assign": "Y", "filterobj": `{"name":"DEMO"}`,
			"userfilter": `{"ids":[1]}`, "reject_num": nil} {
			if phase[key] != want {
				t.Fatalf("%s: got %v want %v", key, phase[key], want)
			}
		}
		if f.row("au_process", pid)["filterobj"] != phase["filterobj"] {
			t.Fatal("filter not copied to both levels")
		}
		if f.count("select status from au_process_tpl where id=$1", id) != 1 {
			t.Fatal("template status was changed by generator")
		}
		if f.count("select count(*) from au_phase_user where au_phase_id=$1 and userlink='ownerid'", phaseID) != 1 {
			t.Fatal("optional link missing")
		}
		f.call("POST", path, map[string]any{"version": 2}, f.prefix+"mapping-key", 409)
		f.call("POST", path, map[string]any{"version": 1}, f.prefix+"another-key", 409)
		f.call("PATCH", fmt.Sprintf("/data/au_process_tpl/%d", id), map[string]any{"priority": 99, "_version": 1}, "", 200)
		if f.row("au_process", pid)["priority"] != float64(10) {
			t.Fatal("template edit mutated generated process")
		}
	})
	t.Run("TemplateFailureRollsBackAllGeneratedRows", func(t *testing.T) {
		id := f.template("rollback")
		pid := f.process("existing-phase")
		f.phase(pid, "rollback", 10) // Process INSERT succeeds, phase name fails: entire generation must roll back.
		f.call("POST", fmt.Sprintf("/d/templates/%d/generate", id), map[string]any{"version": 1}, f.prefix+"rollback-key", 409)
		if f.count("select count(*) from au_process where name=$1", f.prefix+"rollback") != 0 {
			t.Fatal("partial process persisted")
		}
		if f.count("select count(*) from au_template_operation where idempotency_key=$1", f.prefix+"rollback-key") != 0 {
			t.Fatal("failed receipt persisted")
		}
		long := f.template(strings.Repeat("长", 81))
		f.call("POST", fmt.Sprintf("/d/templates/%d/generate", long), map[string]any{"version": 1}, f.prefix+"long", 422)
		f.call("POST", "/data/au_process_tpl", map[string]any{"name": f.prefix + "invalid", "sys_table_id": 10010, "sys_column1_id": 20}, "", 422)
		f.call("POST", "/data/au_process", map[string]any{
			"name": f.prefix + "sql", "sys_table_id": 10010, "filterobj": "<filter><sql>select 1</sql></filter>",
		}, "", 422)
	})
	t.Run("ConcurrentTemplateGenerateOneProcess", func(t *testing.T) {
		id := f.template("concurrent")
		path := fmt.Sprintf("/d/templates/%d/generate", id)
		var wg sync.WaitGroup
		codes := make(chan int, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				code, _ := f.send("POST", path, map[string]any{"version": 1}, f.prefix+"concurrent-key")
				codes <- code
			}()
		}
		wg.Wait()
		close(codes)
		for code := range codes {
			if code != 200 {
				t.Fatalf("idempotent race: %d", code)
			}
		}
		if f.count("select count(*) from au_process where name=$1", f.prefix+"concurrent") != 1 {
			t.Fatal("duplicate process")
		}
		other := f.template("different-keys")
		path = fmt.Sprintf("/d/templates/%d/generate", other)
		codes = make(chan int, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				c, _ := f.send("POST", path, map[string]any{"version": 1}, fmt.Sprintf("%skey-%d", f.prefix, i))
				codes <- c
			}(i)
		}
		wg.Wait()
		close(codes)
		success := 0
		duplicates := 0
		for code := range codes {
			if code == 200 {
				success++
			} else if code == 409 {
				duplicates++
			} else {
				t.Fatalf("unexpected race result %d", code)
			}
		}
		if success != 1 || duplicates != 1 {
			t.Fatal("different keys must create once")
		}
	})
	t.Run("DefinitionDeletePolicy", func(t *testing.T) {
		pid := f.process("draft")
		phase := f.phase(pid, "draft-phase", 10)
		f.create("au_phase_user", map[string]any{"au_phase_id": phase, "sys_user_id": 1})
		f.call("DELETE", fmt.Sprintf("/data/au_process/%d", pid), nil, "", 200)
		if f.count("select count(*) from au_phase where au_process_id=$1", pid) != 0 {
			t.Fatal("draft children remain")
		}
		pid = f.process("history")
		phase = f.phase(pid, "history-phase", 10)
		_, err := f.db.Exec(context.Background(), "insert into au_phaseinstance(au_process_id,au_phase_id,state) values($1,$2,'W')", pid, phase)
		if err != nil {
			t.Fatal(err)
		}
		f.call("DELETE", fmt.Sprintf("/data/au_process/%d", pid), nil, "", 409)
		if _, err = f.db.Exec(context.Background(), "update au_phaseinstance set state='A' where au_process_id=$1", pid); err != nil {
			t.Fatal(err)
		}
		result := f.call("DELETE", fmt.Sprintf("/data/au_process/%d", pid), nil, "", 200)
		if result["effect"] != "archived" || f.row("au_process", pid)["isactive"] != "N" {
			t.Fatal("not archived", result)
		}
		if f.count("select count(*) from au_phaseinstance where au_process_id=$1", pid) != 1 {
			t.Fatal("history deleted")
		}
	})
	t.Run("GeneratePermissionReadOnlyAndForgedIdentity", func(t *testing.T) {
		id := f.template("permissions")
		f.call("POST", fmt.Sprintf("/d/templates/%d/generate", id), map[string]any{"version": 1, "actor": 1}, f.prefix+"identity", 400)
		// Same authenticated account, live grant revocation must take effect on the next request.
		_, err := f.db.Exec(context.Background(), "update b_groupperm set permission=1 where group_id=1 and sys_directory_id=130203")
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			_, _ = f.db.Exec(context.Background(), "update b_groupperm set permission=7 where group_id=1 and sys_directory_id=130203")
		}()
		f.call("POST", fmt.Sprintf("/d/templates/%d/generate", id), map[string]any{"version": 1}, f.prefix+"no-permission", 403)
		f.call("POST", fmt.Sprintf("/d/templates/%d/submit", id), map[string]any{"version": 1}, f.prefix+"no-submit", 403)
		if _, err = f.db.Exec(context.Background(), "update b_groupperm set permission=5 where group_id=1 and sys_directory_id=130203"); err != nil {
			t.Fatal(err)
		}
		f.call("POST", fmt.Sprintf("/d/templates/%d/generate", id), map[string]any{"version": 1}, f.prefix+"no-write", 403)
		f.call("POST", fmt.Sprintf("/d/templates/%d/submit", id), map[string]any{"version": 1}, f.prefix+"submit-only", 200)
	})
	t.Run("TemplateSubmitAndVoid", func(t *testing.T) {
		id := f.template("submit")
		result := f.call("POST", fmt.Sprintf("/d/templates/%d/submit", id), map[string]any{"version": 1}, f.prefix+"submit-key", 200)
		if result["message"] != workflow.GenerationMessage {
			t.Fatal("submission mapper drift")
		}
		f.call("POST", fmt.Sprintf("/d/templates/%d/void", id), map[string]any{"version": f.row("au_process_tpl", id)["version"]}, "", 200)
		f.call("POST", fmt.Sprintf("/d/templates/%d/generate", id), map[string]any{"version": f.row("au_process_tpl", id)["version"]}, f.prefix+"void-generate", 409)
		if f.count("select status from au_process_tpl where id=$1", id) != 1 {
			t.Fatal("void changed status")
		}
	})
}
