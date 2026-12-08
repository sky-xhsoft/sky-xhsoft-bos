package app

import (
	"testing"
	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/testutil"
)

func TestSMSReportPackage(t *testing.T) {
	ctx := t.Context()
	tx, err := security.BeginPolicy(ctx, testutil.InstalledDB(t), true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = published.Publish(ctx, tx, nil, "f510 unit"); err != nil {
		t.Fatal(err)
	}
	sub, err := security.LoadSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	m := b.Manifest{Key: "f510.sms", Version: 1}
	add := func(key, kind string, values, refs map[string]string) {
		m.Items = append(m.Items, b.Item{Key: key, Type: kind, Phase: b.Phase(kind), Source: 1, Policy: "preserve", Values: values, Refs: refs})
	}
	add("host", "base-form", map[string]string{"name": "sys_dw_tools"}, nil)
	add("queue", "base-queue", map[string]string{"name": "SMS_REPORT"}, nil)
	add("process", "base-sms-process", map[string]string{"name": "短信报表", "handler_key": "sms.report", "handler_version": "1"}, nil)
	add("binding", "sms-report-binding", map[string]string{"recipient_policy": "requester", "isactive": "Y"}, map[string]string{"sys_table_id": "host", "report_or_view_ref": "host", "sys_process_id": "process", "queue_id": "queue"})
	for i := 0; i < 2; i++ {
		p := packageInstall{ctx: ctx, tx: tx, subject: sub, manifest: m}
		changed, err := p.install()
		if err != nil || changed != (i == 0) {
			t.Fatalf("install %d %v %v", i, changed, err)
		}
	}
	var count int
	if err = tx.QueryRow(ctx, `select count(*) from xhsky_meta_runtime.sys_sms_report_binding b join xhsky_meta_runtime.sys_processqueue q on q.id=b.queue_id join xhsky_meta_runtime.sys_process p on p.id=b.sys_process_id where q.name='SMS_REPORT' and p.handler_key='sms.report' and b.recipient_policy='requester'`).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
