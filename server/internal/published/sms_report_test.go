package published

import (
	"strings"
	"testing"
)

func TestSMSReportSnapshot(t *testing.T) {
	ctx := t.Context()
	tx, err := calculationTestConn(t, ctx).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	host := map[string]any{"id": 99, "name": "sample", "issms": "Y", "isactive": "Y"}
	q := map[string]any{"id": 33, "name": "SMS_REPORT", "isactive": "Y"}
	proc := map[string]any{"id": 42, "handler_key": "sms.report", "handler_version": "1", "isactive": "Y"}
	s := Snapshot{"sys_table": {host}, "sys_processqueue": {q}, "sys_process": {proc}}
	out, err := restoreSMSReports(ctx, tx, s)
	if err != nil {
		t.Fatal(err)
	}
	b := out["sys_sms_report_binding"]
	if len(b) != 1 || integer(b[0]["queue_id"]) != 33 || integer(b[0]["sys_process_id"]) != 42 || text(b[0]["recipient_policy"]) != "admin_group" {
		t.Fatal(b)
	}
	out["sys_sms_report_binding"] = []map[string]any{}
	if _, err = restoreSMSReports(ctx, tx, out); err != nil || len(out["sys_sms_report_binding"]) != 0 {
		t.Fatal("空绑定被恢复", err)
	}
	delete(s, "sys_sms_report_binding")
	q["sys_org_id"] = int64(18)
	if _, err = restoreSMSReports(ctx, tx, s); err == nil || !strings.Contains(err.Error(), "SMS_REPORT") {
		t.Fatal("跨范围队列", err)
	}
}
