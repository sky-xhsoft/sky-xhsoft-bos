package managedaction

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"xh-sky/server/internal/security"
)

type fakeHost struct {
	calls  []string
	fields map[string]any
	params map[string]any
	rows   []Ref
	fail   error
}

func (h *fakeHost) log(format string, args ...any) error {
	h.calls = append(h.calls, fmt.Sprintf(format, args...))
	return h.fail
}
func (h *fakeHost) Param(key string) (any, error) { return h.params[key], h.log("param %s", key) }
func (h *fakeHost) Get(r Ref, field string) (any, error) {
	if field == "id" {
		return r.ID, h.log("get %s/%d.id", r.Table, r.ID)
	}
	return h.fields[field], h.log("get %s/%d.%s", r.Table, r.ID, field)
}
func (h *fakeHost) Select(table string, id int64) (Ref, error) {
	return Ref{table, id}, h.log("select %s/%d", table, id)
}
func (h *fakeHost) Find(table string, where []Filter) (Ref, error) {
	return Ref{table, 77}, h.log("find %s %v", table, where)
}
func (h *fakeHost) Query(table string, where []Filter, limit int) ([]Ref, error) {
	return h.rows, h.log("query %s %v %d", table, where, limit)
}
func (h *fakeHost) Create(table string, values map[string]any, controlled []string) (Ref, error) {
	return Ref{table, 88}, h.log("create %s %v %v", table, values, controlled)
}
func (h *fakeHost) Update(r Ref, values map[string]any, controlled []string) (Ref, error) {
	return r, h.log("update %s/%d %v %v", r.Table, r.ID, values, controlled)
}
func (h *fakeHost) Remove(r Ref) error { return h.log("remove %s/%d", r.Table, r.ID) }

var env = ScriptEnv{Record: Ref{"crm_task", 5}, IDs: []int64{5}, Now: time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)}

func run(t *testing.T, src string, h *fakeHost) (ScriptResult, error) {
	t.Helper()
	return RunScript(t.Context(), src, env, h)
}

func TestScriptAPI(t *testing.T) {
	h := &fakeHost{fields: map[string]any{"done_at": nil, "subject": "回访"}, params: map[string]any{"note": "备注"},
		rows: []Ref{{"crm_contact", 1}, {"crm_contact", 2}}}
	r, err := run(t, `
let log = null;
if (api.text(api.field('done_at')) === '') {
  api.update(api.record, {done_at: api.now()}, {controlled: ['done_at']});
}
log = api.create('crm_activity', {task_id: api.record, subject: api.get(api.record, 'subject'), note: api.param('note'), amount: 1.5, due: api.addDays(api.today(), 3)});
const account = api.find('crm_account', {code: 'A', parent_id: {ne: null}});
for (const row of api.query('crm_contact', [['account_id', 'eq', account.id], ['name', 'ne', 'x']], {limit: 10})) api.remove(row);
api.select('crm_account', String(account.id));
return {open: log, message: '已记录 ' + api.round(2.345, 2) + ' ' + api.daysBetween('2026-11-01', '2026-11-28') + ' ' + api.ids.length};
`, h)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"get crm_task/5.done_at",
		"update crm_task/5 map[done_at:2026-11-28T10:00:00Z] [done_at]",
		"get crm_task/5.subject",
		"param note",
		"create crm_activity map[amount:1.5 due:2026-12-01 note:备注 subject:回访 task_id:5] []",
		"find crm_account [{code eq A} {parent_id ne <nil>}]",
		"query crm_contact [{account_id eq 77} {name ne x}] 10",
		"remove crm_contact/1", "remove crm_contact/2",
		"select crm_account/77",
	}
	if strings.Join(h.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s", strings.Join(h.calls, "\n"))
	}
	if r.Open == nil || *r.Open != (Ref{"crm_activity", 88}) || r.Message != "已记录 2.35 27 1" {
		t.Fatalf("%+v", r)
	}
}

func status(err error) int {
	var e *security.Error
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

func TestScriptErrors(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"let a = 1;\nlet b = ;", "第 2 行第 9 列"},
		{"let a = 1 +* 2;", "第 1 行第 12 列 Unexpected token *"},
		{"}); api.remove(api.record); (function () {", "完整的函数体"},
		{"", "脚本为空"},
		{"const a = 1;\na = 2;", "第 2 行"},
		{"\n\nnull.x", "第 3 行第 6 列：TypeError"},
		{"let x = 1;\n  undefinedName + 1", "第 2 行第 3 列：ReferenceError: undefinedName is not defined"},
		{"\nthrow new Error('坏了')", "第 2 行第 7 列：Error: 坏了"},
		{"api.update(api.record, {})", "至少一个字段"},
		{"api.select('t', 'abc')", "请选择有效目标对象"},
		{"api.update(null, {a: 1})", "引用的对象为空"},
		{"api.create('t', {a: {b: 1}})", "字段 a 的值"},
		{"api.query('t', {}, {limit: 501})", "limit"},
		{"return 5", "返回值须为对象"},
		{"return {navigate: api.record}", "只能包含 open、message"},
		{"api.record.id = 9", "Cannot assign to read only property 'id'"},
		{"api.extra = 1", "TypeError"},
		{"globalThis.require('fs')", "TypeError"},
		{"function f() { return f() } f()", "调用层次过深"},
	} {
		h := &fakeHost{}
		_, err := run(t, tc.src, h)
		if err == nil || !strings.Contains(err.Error(), tc.want) || status(err) != 422 {
			t.Errorf("%q: %v (status %d), want %q", tc.src, err, status(err), tc.want)
		}
	}
	// Syntax is checked by CompileScript with the same message.
	if err := CompileScript("if (x) {\n  y(\n}"); err == nil || !strings.Contains(err.Error(), "第 3 行") {
		t.Fatal(err)
	}
	if err := CompileScript("api.fail('x')"); err != nil {
		t.Fatal(err)
	}
	if err := CompileScript(strings.Repeat(" ", MaxScript+1)); err == nil {
		t.Fatal("accepted oversized script")
	}
}

func TestScriptBusinessErrorAndHostErrorsCannotBeCaught(t *testing.T) {
	h := &fakeHost{}
	_, err := run(t, "try { api.fail('额度不足') } catch (e) {}\napi.create('t', {a: 1})", h)
	if err == nil || !strings.Contains(err.Error(), "第 1 行第 15 列：额度不足") || status(err) != 422 || len(h.calls) != 0 {
		t.Fatalf("%v %v", err, h.calls)
	}
	denied := security.Deny("没有修改权限")
	h = &fakeHost{fail: denied}
	_, err = run(t, "try { api.update(api.record, {a: 1}) } catch (e) {}\napi.create('t', {a: 1})", h)
	if !errors.Is(err, denied) || len(h.calls) != 1 {
		t.Fatalf("%v %v", err, h.calls)
	}
}

func TestScriptLimits(t *testing.T) {
	timed := func(src string) error {
		_, err := runScript(t.Context(), src, env, &fakeHost{}, 100*time.Millisecond)
		return err
	}
	start := time.Now()
	err := timed("while (true) {}")
	if err == nil || !strings.Contains(err.Error(), "执行超过") || time.Since(start) > 5*time.Second {
		t.Fatal(err)
	}
	err = timed("try { while (true) {} } catch (e) {} finally { api.create('t', {a: 1}) }")
	if err == nil || !strings.Contains(err.Error(), "执行超过") {
		t.Fatal(err)
	}
	h := &fakeHost{}
	_, err = run(t, "for (;;) api.field('name')", h)
	if err == nil || !strings.Contains(err.Error(), "超过 2000 次") || len(h.calls) != MaxScriptCalls {
		t.Fatal(err, len(h.calls))
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = RunScript(ctx, "while (true) {}", env, &fakeHost{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
