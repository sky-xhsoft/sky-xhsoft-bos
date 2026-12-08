package published

import (
	"strings"
	"testing"
)

func TestF509NotificationSnapshot(t *testing.T) {
	ctx := t.Context()
	tx, err := calculationTestConn(t, ctx).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	s, err := Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	delete(s, "sys_notification_source")
	delete(s, "sys_notification_template")
	if _, err = tx.Exec(ctx, "update public.sys_notification_source set label='unpublished'"); err != nil {
		t.Fatal(err)
	}
	restored, err := restoreNotifications(ctx, tx, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored["sys_notification_source"]) != 3 {
		t.Fatal(restored["sys_notification_source"])
	}
	for _, src := range restored["sys_notification_source"] {
		if src["label"] == "unpublished" {
			t.Fatal("draft leaked", src)
		}
	}
	restored["sys_notification_source"][0]["provider_key"] = "external.shell"
	if len(notificationIssues(restored)) == 0 {
		t.Fatal("未登记的提供方进入发布")
	}
	restored["sys_notification_source"] = []map[string]any{}
	modern, err := restoreNotifications(ctx, tx, restored)
	if err != nil || len(modern["sys_notification_source"]) != 0 {
		t.Fatal(err, "恢复空配置时重建了来源")
	}
	s["sys_action"] = []map[string]any{{"id": 1082, "name": "u_message_origobj", "sys_table_id": 17624, "actiontype": "bsh", "scripts": "custom"}}
	if _, err = restoreNotifications(ctx, tx, s); err == nil || !strings.Contains(err.Error(), "customized executable") {
		t.Fatal(err)
	}
}
