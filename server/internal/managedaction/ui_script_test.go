package managedaction

import (
	"strings"
	"testing"

	"xh-sky/server/internal/security"
)

func TestParseUIScript(t *testing.T) {
	for src, effect := range map[string]string{
		`ui.effect("identity.password")`:                                                               "identity.password",
		"// 修改密码\nui.effect('identity.password', {mode: 'self'});":                                     "identity.password",
		`if (context.record.status === 1) ui.effect("notice.submit"); else ui.effect("notice.submit")`: "notice.submit",
		`if (await ui.confirm("打开？")) ui.openObject(context.table, context.id)`:                        "",
		`ui.effect("jobs.trigger.check"); ui.effect("jobs.trigger.preview")`:                           "jobs.trigger.check,jobs.trigger.preview",
		`ui.message("完成"); return`:                                                                     "",
	} {
		s, err := ParseUIScript(src)
		if err != nil || strings.Join(s.Effects, ",") != effect {
			t.Errorf("%q: %+v %v", src, s, err)
		}
	}
	for src, want := range map[string]string{
		"":                              "界面脚本为空",
		"ui.message('a')\nui.effect(":   "第 2 行",
		`ui.fetch("/api")`:              "不支持 ui.fetch",
		`const k = "a.b"; ui.effect(k)`: "字符串常量",
		`ui.effect("")`:                 "未登记",
		`ui["effect"]("unknown")`:       "直接调用",
		`const effect=ui.effect; effect("unknown")`: "直接调用",
		`}); fetch("/x"); (async function() {`:      "语法错误",
		`await import("https://x.test/a.js")`:       "语法错误",
		strings.Repeat(" ", MaxUIScript+1):          "超过",
	} {
		if _, err := ParseUIScript(src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %s", src, err, want)
		}
	}
	if _, err := ParseUIScript("ui.effect(\"a\")\n  ui.close(1"); err == nil || !strings.Contains(err.Error(), "第 2 行") {
		t.Errorf("syntax error position: %v", err)
	}
}

func TestScriptUIEffect(t *testing.T) {
	key, effect, ok := ScriptUIEffect(`ui.effect("message.void")`, "sys_message")
	if !ok || key != "message.void" || effect.Operation != security.Void || !effect.Lifecycle {
		t.Fatal(key, effect, ok)
	}
	if _, effect, ok = ScriptUIEffect(`ui.effect("jobs.trigger.preview")`, "sys_trigger"); !ok || !effect.Draft {
		t.Fatal("draft preview", effect, ok)
	}
	if _, _, ok = ScriptUIEffect(`ui.effect("message.void")`, "sys_users"); ok {
		t.Fatal("accepted an effect of another host")
	}
	if _, _, ok = ScriptUIEffect(`ui.effect("certificate.view")`, "sys_v_param"); ok {
		t.Fatal("accepted a handler result effect in a script")
	}
	if key, effect, ok = ScriptUIEffect(`ui.openList("sys_users")`, "sys_users"); !ok || key != "" || effect.Operation != security.Query {
		t.Fatal("plain script", key, effect, ok)
	}
	if key, ok := HandlerUIEffect("go:f.certificate", "sys_v_param"); !ok || key != "certificate.view" {
		t.Fatal("certificate handler", key, ok)
	}
	if _, ok := HandlerUIEffect("go:f.certificate", "sys_param"); ok {
		t.Fatal("certificate handler on another host")
	}
}
