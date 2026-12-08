package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"xh-sky/server/internal/catalog"
)

// H7 SYS-01: the system-table buttons are registered actions whose record
// filters and permission bits decide visibility.
func TestRegisteredSystemTableActions(t *testing.T) {
	c := newAPITest(t)
	ctx := t.Context()
	actions := func(path string) map[int64]catalog.Action {
		t.Helper()
		var list []catalog.Action
		c.json("GET", path, nil, 200, &list)
		out := map[int64]catalog.Action{}
		for _, a := range list {
			out[a.ID] = a
		}
		return out
	}
	var client, org int64
	if err := c.db.QueryRow(ctx, "select coalesce(sys_client_id,0),coalesce(sys_org_id,0) from xhsky_user where id=1").Scan(&client, &org); err != nil {
		t.Fatal(err)
	}
	var message, notice int64
	if err := c.db.QueryRow(ctx, `insert into sys_message(sys_client_id,sys_org_id,msgtype,state,scheduletime,subject,ownerid)
 values($1,$2,'sms','2',now(),'H7消息',1) returning id`, client, org).Scan(&message); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, `insert into sys_notice2(sys_client_id,sys_org_id,no,msgtype,title,recipients,status,ownerid)
 values($1,$2,'H7-'||clock_timestamp(),'sms','H7通知','{"addresses":["local:h7"]}',1,1) returning id`, client, org).Scan(&notice); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from sys_message where id=$1 or notice_id=$2", message, notice)
		_, _ = c.db.Exec(ctx, "delete from sys_notice2 where id=$1", notice)
	})

	got := actions(fmt.Sprintf("/b/actions/sys_notice2?id=%d", notice))
	if a := got[189403]; !a.Enabled || a.UIEffect != "notice.submit" || !a.ReadOnly {
		t.Fatalf("submit not offered on a draft notice: %+v", got)
	}
	if _, ok := got[189404]; ok {
		t.Fatal("unsubmit offered before submission")
	}
	execSQL(t, c, "update sys_notice2 set status=2 where id=$1", notice)
	got = actions(fmt.Sprintf("/b/actions/sys_notice2?id=%d", notice))
	if _, ok := got[189403]; ok || !got[189404].Enabled {
		t.Fatalf("wrong notice actions after submission: %+v", got)
	}
	execSQL(t, c, "update sys_notice2 set handletime=now() where id=$1", notice)
	if _, ok := actions(fmt.Sprintf("/b/actions/sys_notice2?id=%d", notice))[189404]; ok {
		t.Fatal("unsubmit offered after handling")
	}

	got = actions(fmt.Sprintf("/b/actions/sys_message?id=%d", message))
	if _, restore := got[189406]; !got[189405].Enabled || restore {
		t.Fatalf("wrong active message actions: %+v", got)
	}
	execSQL(t, c, "update sys_message set isactive='N' where id=$1", message)
	got = actions(fmt.Sprintf("/b/actions/sys_message?id=%d", message))
	if _, void := got[189405]; void || got[189406].UIEffect != "message.void" {
		t.Fatalf("wrong voided message actions: %+v", got)
	}
	var effect catalog.Effect
	c.json("POST", "/b/actions/sys_message/189406/execute", map[string]any{
		"ids": []int64{message}, "request_key": "h7-message-restore", "confirmed": true}, 200, &effect)
	if effect.Code != 10 || effect.UI != "message.void" || effect.Target != str(message) {
		t.Fatalf("wrong restore effect: %+v", effect)
	}
	// I3: the receipt carries the ui script the browser sandbox runs and the effects it may open.
	if effect.Script != `ui.effect("message.void")` || !slices.Equal(effect.UIEffects, []string{"message.void"}) {
		t.Fatalf("ui script not issued: %+v", effect)
	}
	worker := c.send("GET", "/b/ui-worker.js", nil)
	if h := worker.Header(); worker.Code != 200 || !strings.HasPrefix(h.Get("Content-Type"), "text/javascript") ||
		!strings.Contains(h.Get("Content-Security-Policy"), "connect-src 'none'") || !strings.Contains(worker.Body.String(), "lockDown") {
		t.Fatalf("ui worker: %d %v", worker.Code, h)
	}

	// The draft expression preview also opens on an unsaved timer.
	preview := actions("/b/actions/sys_trigger")[189400]
	if !preview.Enabled || !preview.DraftPreview || !preview.ReadOnly {
		t.Fatalf("missing draft preview: %+v", preview)
	}
	effect = catalog.Effect{}
	c.json("POST", "/b/actions/sys_trigger/189400/execute", map[string]any{"request_key": "h7-trigger-preview"}, 200, &effect)
	if effect.Code != 10 || effect.UI != "jobs.trigger.preview" || effect.Target != "" {
		t.Fatalf("wrong draft preview effect: %+v", effect)
	}
	// Other UI effects still require one saved record.
	c.json("POST", "/b/actions/sys_message/189406/execute", map[string]any{"request_key": "h7-message-none"}, 422, nil)

	param := c.fixtureID("select id from sys_v_param order by id limit 1")
	if a := actions(fmt.Sprintf("/b/actions/sys_v_param?id=%d", param))[189408]; !a.Enabled || a.UIEffect != "param.effective" {
		t.Fatal("missing parameter rule action", a)
	}
}
