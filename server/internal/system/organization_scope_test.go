package system

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestBusinessOrganizationScope(t *testing.T) {
	db := migratedDB(t)
	ctx := context.Background()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	ctx = WithTx(ctx, tx)
	if _, err := tx.Exec(ctx, `insert into sys_org(id,sys_client_id,parent_org_id,name) values
		(987810,1,1,'F2分部'),(987811,1,987810,'F2门店'),(987812,1,1,'F2平级'),(987813,2,null,'F2外租户');
		update xhsky_user set sys_org_id=987810 where id=1;
		insert into sys_notice2(id,sys_client_id,sys_org_id,no,msgtype,title,recipients)
		select id,tenant,org,id::text,'sms','F2','{"addresses":["local:f2"]}' from (values
		(987820,1,987810),(987821,1,987811),(987822,1,null),(987823,1,0),
		(987824,1,1),(987825,1,987812),(987826,2,0),(987827,2,987810)) v(id,tenant,org)`); err != nil {
		t.Fatal(err)
	}
	s := NewService(db)
	sub, err := s.ResolveSubject(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	for id := int64(987820); id <= 987827; id++ {
		_, err := s.scopedRow(ctx, tx, sub, "sys_notice2", id, true)
		if id <= 987823 && err != nil || id > 987823 && (err == nil || err.Error() != "记录不存在或不可访问") {
			t.Fatal(id, err)
		}
	}
	if _, err := s.Save(ctx, sub, "sys_notice2", 987821, map[string]any{"version": 1, "title": "F2总部修改"}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `insert into b_groupperm(group_id,sys_directory_id,permission)
		select 1,sys_directory_id,0 from xhsky_meta_runtime.sys_table where name='SYS_NOTICE2'
		on conflict(group_id,sys_directory_id) do update set permission=0`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(ctx, sub, "sys_notice2", 987821, map[string]any{"version": 2, "title": "F2越权"}); err == nil {
		t.Fatal("saved descendant after revoking directory permission")
	}
	var title string
	if err := tx.QueryRow(ctx, "select title from sys_notice2 where id=987821").Scan(&title); err != nil || title != "F2总部修改" {
		t.Fatal(title, err)
	}
}

func TestJobRunOrganizationScope(t *testing.T) {
	f := fixtureJobs(t, HandlerSpec{}, handlerFunc(func(context.Context, pgx.Tx, RunContext) (JobResult, error) { return JobResult{}, nil }))
	run := f.enqueue(t, map[string]any{}, "organization")
	ctx := context.Background()
	tx, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	ctx = WithTx(ctx, tx)
	if _, err := tx.Exec(ctx, `insert into sys_org(id,sys_client_id,parent_org_id,name) values
		(987830,1,1,'F2任务分部'),(987831,1,987830,'F2任务门店'),(987832,1,1,'F2任务平级');
		update xhsky_user set sys_org_id=987830 where id=1`); err != nil {
		t.Fatal(err)
	}
	sub, err := f.s.ResolveSubject(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `update sys_pinstance set sys_org_id=987831
		where id=(select instance_id from xhsky_c_job_run where id=$1)`, run.RunID); err != nil {
		t.Fatal(err)
	}
	for _, org := range []int64{987832, 0, 987831} {
		if _, err := tx.Exec(ctx, "update xhsky_c_job_run set org_id=$2 where id=$1", run.RunID, org); err != nil {
			t.Fatal(err)
		}
		_, err := f.s.readRun(ctx, sub, run.RunID)
		if org == 987832 {
			if err == nil || err.Error() != "运行不存在" {
				t.Fatal(org, err)
			}
			if err := f.s.CancelTx(ctx, tx, sub, run.RunID, 1); err == nil || err.Error() != "运行不存在" {
				t.Fatal("cancel sibling", err)
			}
		} else if err != nil {
			t.Fatal(org, err)
		}
	}
	if err := f.s.CancelTx(ctx, tx, sub, run.RunID, 1); err != nil {
		t.Fatal("cancel descendant", err)
	}
}
