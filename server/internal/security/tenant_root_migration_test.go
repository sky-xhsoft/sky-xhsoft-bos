package security_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/testutil"
)

func TestTenantRootMigration1019(t *testing.T) {
	ctx := context.Background()
	sql, err := os.ReadFile("../../migrations/1019_tenant_root_organizations.sql")
	if err != nil {
		t.Fatal(err)
	}
	// 1019 predates the 1051 rename: replay it under the current object names.
	sql = []byte(testutil.CurrentSchemaSQL(string(sql)))
	exec := func(t *testing.T, tx pgx.Tx, q string) {
		t.Helper()
		if _, err := tx.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	check := func(t *testing.T, tx pgx.Tx, q string) {
		t.Helper()
		var ok bool
		if err := tx.QueryRow(ctx, q).Scan(&ok); err != nil || !ok {
			t.Fatal(q, err)
		}
	}
	t.Run("Empty", func(t *testing.T) {
		tx := organizationTestTx(t)
		// Empty pre-seed tables in an isolated schema, rolled back with the fixture.
		exec(t, tx, `alter schema public rename to f2_installed;
			create schema public;
			create table public.xhsky_user (like f2_installed.xhsky_user);
			create table public.sys_org (like f2_installed.sys_org);
			create table public.xhsky_c_job_run (like f2_installed.xhsky_c_job_run);
			create table public.d_workflow_round (like f2_installed.d_workflow_round);
			alter table public.d_workflow_round drop column tenant_id;
			create table public.xhsky_c_notification (like f2_installed.xhsky_c_notification)`)
		exec(t, tx, string(sql))
		check(t, tx, "select not exists(select from public.sys_org)")
	})
	t.Run("HistoricalRoundOwnership", func(t *testing.T) {
		tx := organizationTestTx(t)
		exec(t, tx, `alter table d_workflow_round drop column tenant_id;
			insert into d_workflow_round(id,document_table,document_id,round_no,snapshot,state,initiator_id)
			  select id,'f2_shared_document',10,id,'{}','A',1 from generate_series(987860,987863) id;
			insert into xhsky_c_notification(tenant_id,org_id,actor_id,event_key,kind,document_table,document_id,recipients,payload)
			  select tenant,1,1,r||':0:BUSINESS_SUBMITTED:1','BUSINESS_SUBMITTED','f2_shared_document',doc,array[1],'{}'
			  from (values (987860,2,10),(987861,1,10),(987861,2,10),(987862,2,11)) n(r,tenant,doc)`)
		exec(t, tx, string(sql))
		check(t, tx, `select array_agg(tenant_id order by id) is not distinct from array[2,null,null,null]::bigint[]
			from d_workflow_round where id between 987860 and 987863`)
		exec(t, tx, "update xhsky_c_notification set tenant_id=3 where event_key='987860:0:BUSINESS_SUBMITTED:1'")
		exec(t, tx, string(sql))
		check(t, tx, "select tenant_id=2 from d_workflow_round where id=987860")
	})
	t.Run("InactivePublishedBusinessTable", func(t *testing.T) {
		tx := organizationTestTx(t)
		exec(t, tx, `create table public.f2_retired(id bigint,sys_client_id bigint,sys_org_id bigint);
			create table public.f2_unbuilt(like public.f2_retired);
			insert into f2_retired values(1,2,1),(2,2,0),(3,2,null),(4,2,620000);
			insert into f2_unbuilt values(1,3,1);
			insert into xhsky_meta_runtime.sys_table(id,name,isactive) values(987870,'F2_RETIRED','N'),(987871,'F2_UNBUILT','N');
			insert into xhsky_meta_runtime.sys_column(id,sys_table_id,dbname,coltype,isactive) values
			  (987872,987870,'ID','NUMBER(10)','Y'),(987873,987870,'SYS_CLIENT_ID','NUMBER(10)','Y'),(987874,987870,'SYS_ORG_ID','NUMBER(10)','Y'),
			  (987875,987871,'SYS_CLIENT_ID','NUMBER(10)','Y'),(987876,987871,'SYS_ORG_ID','NUMBER(10)','Y')`)
		exec(t, tx, string(sql))
		exec(t, tx, "update xhsky_meta_runtime.sys_table set isactive='Y' where id=987870")
		check(t, tx, `select count(*)=3 from f2_retired t join xhsky_legacy.tenant_root_1019 r
			on r.client=t.sys_client_id and r.org=t.sys_org_id where t.id<=3`)
		check(t, tx, "select sys_org_id=620000 from f2_retired where id=4")
		check(t, tx, "select sys_org_id=1 and not exists(select from xhsky_legacy.tenant_root_1019 where client=3) from f2_unbuilt")
	})
	t.Run("SingleTenant", func(t *testing.T) {
		tx := organizationTestTx(t)
		exec(t, tx, `create table public.f2_orders(sys_client_id bigint,sys_org_id bigint);
			insert into public.f2_orders values(1,0),(1,null),(1,1),(null,0),(0,1);
			insert into xhsky_user(username,password_hash,display_name,sys_client_id,sys_org_id) values
			('f2_zero_org','','a',1,0),('f2_null_org','','b',1,null);
			create temp table f2_before as select to_jsonb(o) v from public.sys_org o`)
		exec(t, tx, string(sql))
		check(t, tx, `select (select count(*)=count(v) and count(*)=(select count(*) from f2_before)
			from public.sys_org o left join f2_before on v=to_jsonb(o))
			and to_regclass('xhsky_legacy.tenant_root_1019') is null
			and (select sys_org_id=0 from xhsky_user where username='f2_zero_org')
			and (select sys_org_id is null from xhsky_user where username='f2_null_org')
			and (select array_agg(sys_org_id order by sys_org_id) filter(where sys_client_id=1)
			is not distinct from array[0,1,null]::bigint[] from public.f2_orders)`)
	})
	t.Run("MultipleTenants", func(t *testing.T) {
		tx := organizationTestTx(t)
		exec(t, tx, `insert into public.sys_org(id,sys_client_id,name) values(621001,2,'总部'),(1000345,1,'用户号段');
			insert into xhsky_user(username,password_hash,display_name,sys_client_id,sys_org_id) values
			('f2_a','','a',2,1),('f2_b','','b',2,0),('f2_c','','c',2,null),('f2_d','','d',2,621001),('f2_e','','e',4,1);
			create table public.f2_orders(id bigint,sys_client_id numeric(18),sys_org_id bigint);
			insert into xhsky_meta_runtime.sys_table(id,name,isactive) values
			  (987851,'F2_ORDERS','Y'),(987852,'F2_TENANT_ONLY','Y'),(987853,'F2_IMPORT','Y');
			insert into xhsky_meta_runtime.sys_column(id,sys_table_id,dbname,coltype,isactive) values
			  (987854,987851,'SYS_CLIENT_ID','NUMBER(10)','Y'),(987855,987851,'SYS_ORG_ID','NUMBER(10)','Y'),
			  (987856,987852,'SYS_CLIENT_ID','NUMBER(10)','Y'),(987857,987853,'SYS_CLIENT_ID','NUMBER(10)','Y');
			create table public.f2_import(sys_client_id text,sys_org_id bigint);
			insert into public.f2_import values('N/A',1),('22',1);
			create table public.f2_unpublished(sys_client_id text,sys_org_id bigint);
			insert into public.f2_unpublished values('N/A',1),('23',1);
			create table public.f2_draft(sys_client_id bigint,sys_org_id bigint);
			insert into public.f2_draft values(24,1);
			insert into public.f2_orders values(1,'2','1'),(2,'2','0'),(3,'2',null),(4,'3','1'),(5,'2','621005'),
				(6,'1','0'),(7,null,'1'),(8,'0',null);
			create table public.f2_tenant_only(sys_client_id bigint);
			insert into public.f2_tenant_only values(5);
			insert into sys_trigger(id,name,cron,timezone) values(987870,'F2 timer','0 0 0 * * ?','UTC');
			insert into sys_processqueue(id,name,proctype,sys_trigger_id,max_procs) values(987870,'F2 queue','O',987870,-1);
			insert into sys_process(id,name) values(987870,'F2 process');
			insert into sys_pinstance(id,sys_client_id,sys_org_id,orderno,sys_processqueue_id,sys_process_id)
			  values(987870,2,1,1,987870,987870);
			insert into xhsky_c_job_run(id,instance_id,queue_id,tenant_id,org_id,actor_id,handler_key,handler_version,params,status)
			  select id,987870,987870,tenant,org,1,'test','1','{}','succeeded'
			  from (values(987871,2,1),(987872,2,0),(987873,2,621001),(987874,7,1),(987875,1,1)) r(id,tenant,org);
			insert into sys_dw_tools(name,sys_dw_link,sys_client_id,sys_org_id) values('f2_cfg','/f2',6,1)`)
		exec(t, tx, string(sql))
		check(t, tx, `select array_agg(sys_client_id order by id)=array[2,3,4,5,6,7]::bigint[]
			from sys_org where id between 621006 and 621011 and parent_org_id is null and issummary='N' and isactive='Y'`)
		check(t, tx, `select array_agg(sys_org_id order by username)=array[621006,621006,621006,621001,621008]::bigint[]
			from xhsky_user where username like 'f2\_%' escape '\'`)
		check(t, tx, `select array_agg(sys_org_id order by id) is not distinct from
			array[621006,621006,621006,621007,621005,0,1,null]::bigint[] from public.f2_orders`)
		check(t, tx, `select array_agg(org_id order by id)=array[621006,621006,621001,621011,1]::bigint[]
			from xhsky_c_job_run where id between 987871 and 987875`)
		check(t, tx, "select sys_org_id=621006 from sys_pinstance where id=987870")
		check(t, tx, "select not exists(select from sys_org where sys_client_id in (22,23,24))")
		exec(t, tx, "insert into f2_orders values(9,2,0),(10,8,1)")
		exec(t, tx, string(sql))
		check(t, tx, `select array_agg(sys_org_id order by id)=array[621006,621012]::bigint[] from f2_orders where id>=9`)
		exec(t, tx, string(sql))
		check(t, tx, `select count(*)=7 and max(org)=621012 from xhsky_legacy.tenant_root_1019`)
		check(t, tx, "select count(*)=2 from sys_org where sys_client_id=2")
		check(t, tx, "select sys_org_id=1 from sys_dw_tools where name='f2_cfg'")
	})
	t.Run("InvalidUsers", func(t *testing.T) {
		tx := organizationTestTx(t)
		exec(t, tx, `insert into xhsky_user(id,username,password_hash,display_name,sys_client_id) values
			(987861,'f2_zero','','zero',0),(987862,'f2_null','','null',null),(987863,'f2_valid','','valid',8)`)
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = sp.Exec(ctx, string(sql)); err == nil || !strings.Contains(err.Error(), "租户为 0 或空的用户 ID：987861, 987862") {
			t.Fatal(err)
		}
		if err := sp.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		check(t, tx, "select not exists(select from sys_org where sys_client_id=8) and (select sys_org_id=1 from xhsky_user where id=987863)")
	})
}
