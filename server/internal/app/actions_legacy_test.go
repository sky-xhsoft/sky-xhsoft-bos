package app

import (
	"context"
	"fmt"
	"testing"
)

// 第2项（2026-11-13）：原系统 SYS_ACTION 导入（0840）及 4 条 BeanShell 的移植。
func TestLegacyActions(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	type action struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Label   string `json:"label"`
		Enabled bool   `json:"enabled"`
	}
	names := func(path string) map[string]action {
		var list []action
		c.json("GET", path, nil, 200, &list)
		out := map[string]action{}
		for _, a := range list {
			out[a.Name] = a
		}
		return out
	}
	// SYS_USERS 更改USBKEY密钥: FILTER false (no USB Key login) hides it.
	if _, ok := names("/b/actions/sys_users")["user_change_usbkey"]; ok {
		t.Fatal("usbkey action shown")
	}
	var client, org int64
	if err := c.db.QueryRow(ctx, "select coalesce(sys_client_id,0),coalesce(sys_org_id,0) from xhsky_user where id=1").Scan(&client, &org); err != nil {
		t.Fatal(err)
	}
	var message, plain, notice int64
	if err := c.db.QueryRow(ctx, `insert into sys_message(sys_client_id,sys_org_id,msgtype,state,scheduletime,eventinfo,subject,ownerid)
 values($1,$2,'sms','2',now(),'10010_10010','R5触发',1) returning id`, client, org).Scan(&message); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, `insert into sys_message(sys_client_id,sys_org_id,msgtype,state,scheduletime,subject,ownerid)
 values($1,$2,'sms','2',now(),'R5无事件',1) returning id`, client, org).Scan(&plain); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, `insert into sys_notice2(sys_client_id,sys_org_id,no,msgtype,title,recipients,status,ownerid)
 values($1,$2,'R5-'||clock_timestamp(),'sms','R5立刻发送','{"addresses":["local:r5"]}',1,1) returning id`, client, org).Scan(&notice); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from sys_message where id in ($1,$2) or notice_id=$3", message, plain, notice)
		_, _ = c.db.Exec(ctx, "delete from sys_notice2 where id=$1", notice)
	})
	messageActions := names(fmt.Sprintf("/b/actions/sys_message?id=%d", message))
	for _, name := range []string{"u_message_origobj", "u_message_downloadatt", "u_message_copysend"} {
		if !messageActions[name].Enabled {
			t.Fatalf("%s not enabled: %+v", name, messageActions)
		}
	}
	type effect struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Target  string `json:"target"`
		UI      string `json:"ui"`
	}
	execute := func(table string, id int64, ids []int64, key string, status int) effect {
		var out effect
		c.json("POST", fmt.Sprintf("/b/actions/%s/%d/execute", table, id),
			map[string]any{"ids": ids, "request_key": fmt.Sprintf("r5-legacy-%d-%s", notice, key), "confirmed": true}, status, &out)
		return out
	}
	// 触发对象 opens EVENTINFO "<table>_<id>"; without it, the original message.
	if e := execute("sys_message", messageActions["u_message_origobj"].ID, []int64{message}, "origin", 200); e.Code != 7 ||
		e.Target != "sys_table/10010" {
		t.Fatalf("origin %+v", e)
	}
	// The same read receipt must resolve the source again after the link changes.
	execSQL(t, c, "update sys_message set eventinfo=null where id=$1", message)
	if e := execute("sys_message", 1082, []int64{message}, "origin", 200); e.Code != 4 || e.Target != "" {
		t.Fatal("stale source", e)
	}
	if e := execute("sys_message", messageActions["u_message_origobj"].ID, []int64{plain}, "origin-none", 200); e.Code != 4 ||
		e.Message != "只有对象监控器才能定位" {
		t.Fatalf("origin none %+v", e)
	}
	if e := execute("sys_message", messageActions["u_message_downloadatt"].ID, []int64{message}, "attach", 200); e.Code != 4 ||
		e.Message != "没有附件" {
		t.Fatalf("attachment %+v", e)
	}
	// sys_notice2 立刻发送: shown only while status=1 and owned by the user (FILTER).
	sendNow := names(fmt.Sprintf("/b/actions/sys_notice2?id=%d", notice))["u_notice2_sendnow"]
	if sendNow.ID != 1117 || !sendNow.Enabled {
		t.Fatalf("send now %+v", sendNow)
	}
	if e := execute("sys_notice2", 1117, []int64{notice}, "send", 200); e.Code != 1 {
		t.Fatalf("send %+v", e)
	}
	var status int
	if err := c.db.QueryRow(ctx, "select status from sys_notice2 where id=$1", notice).Scan(&status); err != nil || status != 2 {
		t.Fatal("notice not sent", status, err)
	}
	if _, ok := names(fmt.Sprintf("/b/actions/sys_notice2?id=%d", notice))["u_notice2_sendnow"]; ok {
		t.Fatal("send now still shown after sending")
	}
	execute("sys_notice2", 1117, []int64{notice}, "send-again", 403)
	// sys_message 立刻发送 (list): selected rows are copied; nothing selected is refused.
	execute("sys_message", 1121, nil, "copy-none", 422)
	if e := execute("sys_message", 1121, []int64{plain}, "copy", 200); e.Code != 1 {
		t.Fatalf("copy %+v", e)
	}
	execute("sys_message", 1121, []int64{plain}, "copy", 200)
	var copies int
	if err := c.db.QueryRow(ctx, "select count(*) from sys_message where source_message_id=$1", plain).Scan(&copies); err != nil || copies != 1 {
		t.Fatal("copy missing", copies, err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from sys_message where source_message_id=$1", plain) })
}
