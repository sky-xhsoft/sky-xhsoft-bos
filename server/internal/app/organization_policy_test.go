package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/report"
	"xh-sky/server/internal/testutil"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/system"
)

func organizationPolicyFixture(t *testing.T) (*App, *http.Request, pgx.Tx) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var database string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&database); err != nil || !store.IsTestDatabase(database) {
		t.Fatal("isolated test database required")
	}
	var restore meta.Querier = db
	if meta.Current().Source() == meta.SourceEmpty {
		restore = beforeAnnouncementPublication{db}
	}
	t.Cleanup(func() {
		if err := meta.Load(context.Background(), restore); err != nil {
			t.Error(err)
		}
	})
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if err = meta.Load(ctx, tx); err != nil {
		t.Fatal(err)
	}
	ctx = context.WithValue(ctx, transactionKey{}, tx)
	ctx = context.WithValue(ctx, userKey, identity{ID: 1})
	return New(db), httptest.NewRequestWithContext(ctx, "POST", "/api/data/sys_org", nil), tx
}

func TestSummaryOrganizationPromotion(t *testing.T) {
	a, r, tx := organizationPolicyFixture(t)
	ctx := r.Context()
	_, err := tx.Exec(ctx, `insert into sys_org(id,sys_client_id,sys_org_id,name) values
	(8020,1,1,'业务'),(8021,1,1,'仅配置'),(8022,1,1,'可自动汇总'),(8023,1,1,'仅停用用户');
 insert into xhsky_user(username,display_name,password_hash,sys_client_id,sys_org_id,isactive) values('o3_inactive','O3','unused',1,8023,false);
	create table public.o3_business(sys_client_id bigint,sys_org_id text);
	insert into public.o3_business values(1,'8020'),(1,'8020'),(2,'8020'),(1,'0'),(1,null);
	insert into sys_dw_tools(name,sys_dw_link,sys_client_id,sys_org_id) values('O3配置','/o3',1,8021);
	insert into sys_accordion(sys_client_id,sys_org_id) values('1','8021')`)
	if err != nil {
		t.Fatal(err)
	}
	m, err := a.model(ctx, "sys_org")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.secureModel(r, m); err != nil {
		t.Fatal(err)
	}
	save := func(id int64, values map[string]any, reason string) int64 {
		t.Helper()
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer sp.Rollback(ctx)
		saved, err := a.saveWithinTx(r, sp, m, id, values, nil, 0, mutationOptions{})
		if reason != "" {
			if err == nil || !strings.Contains(err.Error(), reason) {
				t.Fatalf("expected %q, got %v", reason, err)
			}
			return 0
		}
		if err != nil {
			t.Fatal(err)
		}
		if err = sp.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return saved
	}
	promote := map[string]any{"issummary": "Y"}
	save(8020, promote, "0 个用户、2 条业务数据")
	save(8023, promote, "1 个用户、0 条业务数据")
	save(8021, promote, "")
	var users int
	if err = tx.QueryRow(ctx, "select count(*) from xhsky_user where sys_client_id=1 and sys_org_id=1").Scan(&users); err != nil || users < 1 {
		t.Fatal(users, err)
	}
	save(1, promote, str(users)+" 个用户")
	save(0, map[string]any{"name": "被拒下级", "parent_org_id": 8020}, "0 个用户、2 条业务数据")
	save(0, map[string]any{"name": "已有汇总下级", "parent_org_id": 8021}, "")
	save(0, map[string]any{"name": "自动提升", "parent_org_id": 8022}, "")
	var flags []string
	if err = tx.QueryRow(ctx, "select array(select issummary::text from sys_org where id in(1,8020,8021,8022) order by id)").Scan(&flags); err != nil ||
		!slices.Equal(flags, []string{"N", "N", "Y", "Y"}) {
		t.Fatal(flags, err)
	}
	var n int
	if err = tx.QueryRow(ctx, "select count(*) from sys_org where name='被拒下级'").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	// O1 retains orphaned positive organization IDs from older installations.
	if _, err = tx.Exec(ctx, `alter table sys_org alter column id restart with 98100;
	insert into public.o3_business values(1,'98100')`); err != nil {
		t.Fatal(err)
	}
	save(0, map[string]any{"name": "历史数据归属", "issummary": "Y"}, "0 个用户、1 条业务数据")
	// Even an inconsistent legacy identity cannot create business rows on a summary.
	if _, err = tx.Exec(ctx, "update xhsky_user set sys_org_id=8021 where id=1"); err != nil {
		t.Fatal(err)
	}
	save(0, map[string]any{"name": "错误归属"}, "非汇总组织")
}

func TestConfigurationOrganizationAssignment(t *testing.T) {
	a, r, tx := organizationPolicyFixture(t)
	ctx := r.Context()
	_, err := tx.Exec(ctx, `insert into sys_org(id,sys_client_id,sys_org_id,parent_org_id,name,issummary) values
	(8100,1,8104,null,'O3总部','Y'),(8101,1,8104,8100,'O3分部','N'),(8102,1,8104,8101,'O3下级','Y'),
	(8103,1,8104,8100,'O3平级','N'),(8104,2,null,null,'O3外租户','N');
	update xhsky_user set sys_org_id=8101 where id=1;
	delete from b_security_admin where user_id=1`)
	if err != nil {
		t.Fatal(err)
	}
	m, err := a.model(ctx, "sys_dw_tools")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.secureModel(r, m); err != nil {
		t.Fatal(err)
	}
	if err = a.resolveDefaults(r, m); err != nil {
		t.Fatal(err)
	}
	f := m.field("sys_org_id")
	if f == nil || f.ReferenceName != "sys_org" || f.Required || !bit(f.Mask, 1) || !bit(f.Mask, 3) || number(f.Default) != 8101 {
		t.Fatalf("unexpected organization control %+v", f)
	}
	picker := func(want ...int64) {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, "GET", "/references/187912?source_table=sys_dw_tools&source_field=sys_org_id", nil)
		refs, err := a.refData(req, 187912, "O3", 50, nil)
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, ref := range refs {
			got = append(got, ref.ID)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("picker returned %v, want %v", got, want)
		}
	}
	save := func(id int64, values map[string]any, want int64) int64 {
		t.Helper()
		if id == 0 {
			values["name"] = "O3下载" + str(want)
			values["sys_dw_link"] = "/o3"
		}
		saved, err := a.saveWithinTx(r, tx, m, id, values, nil, 0, mutationOptions{})
		if want < 0 {
			if err == nil {
				t.Fatalf("unexpected save of %v", values)
			}
			return 0
		}
		if err != nil {
			t.Fatal(values, err)
		}
		var org int64
		if err = tx.QueryRow(ctx, "select coalesce(sys_org_id,0) from sys_dw_tools where id=$1", saved).Scan(&org); err != nil || org != want {
			t.Fatalf("stored %d want %d: %v", org, want, err)
		}
		return saved
	}
	picker(8101, 8102)
	kernel := listopsKernel{app: a, request: r}
	if _, err := kernel.Resolve(ctx, "sys_dw_tools", "sys_org_id", "O3总部"); err == nil {
		t.Fatal("ordinary import accepted ancestor organization name")
	}
	imported := listops.Mutation{Values: map[string]any{"name": "导入归属", "sys_org_id": 8100}}
	if err := kernel.Validate(ctx, tx, "sys_org", imported); err == nil {
		t.Fatal("business import accepted supplied organization")
	}
	delete(imported.Values, "sys_org_id")
	if err := kernel.Validate(ctx, tx, "sys_org", imported); err != nil {
		t.Fatal(err)
	}
	importID, err := kernel.Write(ctx, tx, "sys_org", imported)
	if err != nil {
		t.Fatal(err)
	}
	var importedOrg int64
	if err := tx.QueryRow(ctx, "select sys_org_id from sys_org where id=$1", importID).Scan(&importedOrg); err != nil || importedOrg != 8101 {
		t.Fatal(importedOrg, err)
	}
	self := save(0, map[string]any{}, 8101)
	save(0, map[string]any{"sys_org_id": 8102}, 8102)
	for _, global := range []any{nil, "", 0} {
		save(0, map[string]any{"sys_org_id": global}, -1)
		save(self, map[string]any{"sys_org_id": global}, -1)
	}
	save(self, map[string]any{"sys_org_id": map[string]any{"ak": "O3分部"}}, 8101)
	for _, v := range []any{8100, 8103, 8104, 9999999, "bad", -1, 0.5} {
		save(self, map[string]any{"sys_org_id": v}, -1)
	}
	if _, err = tx.Exec(ctx, "insert into b_security_admin(user_id) values(1)"); err != nil {
		t.Fatal(err)
	}
	picker(8100, 8101, 8102)
	global := save(0, map[string]any{"sys_org_id": 0}, 0)
	save(self, map[string]any{"sys_org_id": nil}, 0)
	if org, err := kernel.Resolve(ctx, "sys_dw_tools", "sys_org_id", "O3总部"); err != nil || number(org) != 8100 {
		t.Fatalf("admin import ancestor %v: %v", org, err)
	}
	save(self, map[string]any{"sys_org_id": 8100}, 8100)
	save(self, map[string]any{"name": "O3管理员改上级"}, 8100)
	for _, shared := range []any{nil, 0} {
		if _, err := tx.Exec(ctx, "update sys_dw_tools set sys_client_id=$2 where id=$1", self, shared); err != nil {
			t.Fatal(err)
		}
		if err := a.authorizeRecord(r, "sys_dw_tools", "Q", self); err != nil {
			t.Fatal(err)
		}
		save(self, map[string]any{"name": "O3保留组织"}, -1)
		save(self, map[string]any{"sys_org_id": nil}, -1)
		save(self, map[string]any{"sys_org_id": 8101}, -1)
		del := httptest.NewRequestWithContext(ctx, "DELETE", "/api/data/sys_dw_tools/"+str(self), nil)
		del.SetPathValue("table", "sys_dw_tools")
		del.SetPathValue("id", str(self))
		if err := a.remove(httptest.NewRecorder(), del); err == nil || !strings.Contains(err.Error(), "不在允许范围") {
			t.Fatal("delete shared tenant ancestor", err)
		}
	}
	if _, err := tx.Exec(ctx, "update sys_dw_tools set sys_client_id=1 where id=$1", self); err != nil {
		t.Fatal(err)
	}
	save(self, map[string]any{"sys_org_id": 8103}, -1)
	save(self, map[string]any{"sys_org_id": 8104}, -1)
	// Concrete system routes have their own versioned persistence path and
	// physically NOT NULL organization column. Exercise create/edit/delete.
	sysctx := system.WithTx(ctx, tx)
	sub, err := a.System.ResolveSubject(sysctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	trigger, err := a.System.Save(sysctx, sub, "sys_trigger", 0, map[string]any{"name": "O3定时器", "cron": "0 0 0 * * ?", "timezone": "UTC", "sys_org_id": 8100})
	if err != nil {
		t.Fatal(err)
	}
	tid := number(trigger["id"])
	var org, version int64
	checkTrigger := func(want int64) {
		t.Helper()
		if err := tx.QueryRow(ctx, "select sys_org_id,version from sys_trigger where id=$1", tid).Scan(&org, &version); err != nil || org != want {
			t.Fatal(org, version, err)
		}
	}
	checkTrigger(8100)
	// SYS_TRIGGER's tenant is NOT NULL. Its legacy shared value is zero.
	if _, err = tx.Exec(ctx, "update sys_trigger set sys_client_id=0 where id=$1", tid); err != nil {
		t.Fatal(err)
	}
	for _, patch := range []map[string]any{{"name": "O3保留组织"}, {"sys_org_id": nil}} {
		patch["version"] = version
		if _, err = a.System.Save(sysctx, sub, "sys_trigger", tid, patch); err == nil {
			t.Fatal("saved shared tenant ancestor", patch)
		}
	}
	if err = a.System.Delete(sysctx, sub, "sys_trigger", tid, version); err == nil {
		t.Fatal("deleted shared tenant ancestor trigger")
	}
	checkTrigger(8100)
	if _, err = tx.Exec(ctx, "update sys_trigger set sys_client_id=1 where id=$1", tid); err != nil {
		t.Fatal(err)
	}

	if _, err = tx.Exec(ctx, "delete from b_security_admin where user_id=1"); err != nil {
		t.Fatal(err)
	}
	for _, org := range []any{0, nil} {
		if _, err := tx.Exec(ctx, "update sys_dw_tools set sys_org_id=$1 where id=$2", org, global); err != nil {
			t.Fatal(err)
		}
		if err := a.authorizeRecord(r, "sys_dw_tools", "Q", global); err != nil {
			t.Fatal("read tenant-global configuration", err)
		}
		save(global, map[string]any{"name": "普通用户修改全局"}, -1)
		if err := a.authorizeRecord(r, "sys_dw_tools", "D", global); err == nil {
			t.Fatal("ordinary user could delete tenant-global configuration")
		}
	}
	if _, err = a.System.Save(sysctx, sub, "sys_trigger", 0, map[string]any{
		"name": "F2全局", "cron": "0 0 0 * * ?", "timezone": "UTC", "sys_org_id": nil,
	}); err == nil || !strings.Contains(err.Error(), "permission.manage") {
		t.Fatal("ordinary system save with global organization", err)
	}
	save(self, map[string]any{"name": "O3普通用户改上级"}, -1)
	if err = a.authorizeRecord(r, "sys_dw_tools", "Q", self); err != nil {
		t.Fatal(err)
	}
	if err = a.authorizeRecord(r, "sys_dw_tools", "D", self); err == nil {
		t.Fatal("ancestor delete allowed")
	}
	if _, err = a.System.Save(sysctx, sub, "sys_trigger", tid, map[string]any{"version": version, "sys_org_id": 8101}); err == nil {
		t.Fatal("ancestor trigger moved")
	}
	if err = a.System.Delete(sysctx, sub, "sys_trigger", tid, version); err == nil {
		t.Fatal("ancestor trigger deleted")
	}
	if _, err = tx.Exec(ctx, "insert into b_security_admin(user_id) values(1)"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.System.Save(sysctx, sub, "sys_trigger", tid, map[string]any{"version": version, "sys_org_id": nil}); err != nil {
		t.Fatal(err)
	}
	checkTrigger(0)
	if _, err := tx.Exec(ctx, "delete from b_security_admin where user_id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.System.Save(sysctx, sub, "sys_trigger", tid, map[string]any{"version": version, "name": "普通用户修改全局定时器"}); err == nil {
		t.Fatal("ordinary user updated tenant-global trigger")
	}
	if err := a.System.Delete(sysctx, sub, "sys_trigger", tid, version); err == nil {
		t.Fatal("ordinary user deleted tenant-global trigger")
	}
	if _, err := tx.Exec(ctx, "insert into b_security_admin(user_id) values(1)"); err != nil {
		t.Fatal(err)
	}
	save(global, map[string]any{"name": "管理员修改全局"}, 0)
	del := httptest.NewRequestWithContext(ctx, "DELETE", "/api/data/sys_dw_tools/"+str(global), nil)
	del.SetPathValue("table", "sys_dw_tools")
	del.SetPathValue("id", str(global))
	if err := a.remove(httptest.NewRecorder(), del); err != nil {
		t.Fatal("admin delete tenant-global configuration", err)
	}
	if _, err = a.System.Save(sysctx, sub, "sys_trigger", tid, map[string]any{"version": version, "sys_org_id": 8100}); err != nil {
		t.Fatal(err)
	}
	checkTrigger(8100)
	if err = a.System.Delete(sysctx, sub, "sys_trigger", tid, version); err != nil {
		t.Fatal(err)
	}
}

func TestConfigurationOrganizationVariableInheritance(t *testing.T) {
	_, r, tx := organizationPolicyFixture(t)
	ctx := r.Context()
	_, err := tx.Exec(ctx, `insert into sys_org(id,sys_client_id,parent_org_id,name,issummary) values
	(8150,1,null,'O3总公司','Y'),(8151,1,8150,'O3门店','N'),(8152,1,8150,'O3平级','N'),(8153,2,null,'O3其他租户','N');
	update xhsky_user set sys_org_id=8151 where id=1;
	insert into sys_user_attr(name,value,sys_org_id,isactive) values
	('O3_PARENT','SYS_USERS.NAME',8150,'Y'),('O3_SELF','SYS_USERS.NAME',8151,'Y'),
	('O3_SIBLING','SYS_USERS.NAME',8152,'Y'),('O3_FOREIGN','SYS_USERS.NAME',8153,'Y')`)
	if err != nil {
		t.Fatal(err)
	}
	values, err := catalog.UserContext(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	vars, err := catalog.LoadSessionVariables(ctx, tx, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"O3_PARENT", "O3_SELF", "O3_SIBLING", "O3_FOREIGN"} {
		_, has := values[key]
		_, loaded := vars["$"+key+"$"]
		want := key == "O3_PARENT" || key == "O3_SELF"
		if has != want || loaded != want {
			t.Fatalf("%s context=%t session=%t want=%t", key, has, loaded, want)
		}
	}
}

func TestCrossTenantVariableWrites(t *testing.T) {
	a, r, tx := organizationPolicyFixture(t)
	ctx := r.Context()
	m, err := a.model(ctx, "sys_user_attr")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.secureModel(r, m); err != nil {
		t.Fatal(err)
	}
	exec := func(q string) {
		t.Helper()
		if _, e := tx.Exec(ctx, q); e != nil {
			t.Fatal(e)
		}
	}
	exec("delete from b_security_admin where user_id=1")
	save := func(id int64, body map[string]any, allow bool) int64 {
		t.Helper()
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer sp.Rollback(ctx)
		saved, err := a.saveWithinTx(r, sp, m, id, body, nil, 0, mutationOptions{})
		if allow != (err == nil) {
			t.Fatalf("save %v allowed=%v: %v", body, allow, err)
		}
		if err == nil {
			if err = sp.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		}
		return saved
	}
	newVar := func(name string) map[string]any {
		return map[string]any{"name": name, "description": name, "value": "SYS_USERS.NAME"}
	}
	private := save(0, newVar("O3_PRIVATE"), true)
	input := newVar("O3_GLOBAL")
	input["sys_org_id"] = nil
	save(0, input, false)
	save(private, map[string]any{"sys_org_id": 0}, false)
	exec("insert into b_security_admin(user_id) values(1)")
	global := save(0, input, true)
	save(private, map[string]any{"sys_org_id": nil}, true)
	exec("delete from b_security_admin where user_id=1")
	save(global, map[string]any{"description": "改全局"}, false)
	if err := a.authorizeRecord(r, "sys_user_attr", "D", global); err == nil {
		t.Fatal("ordinary user could delete global variable")
	}
	if err := a.authorizeRecord(r, "sys_user_attr", "Q", global); err != nil {
		t.Fatal(err)
	}
}

func TestReportPackageOrganizationWrites(t *testing.T) {
	a, r, tx := organizationPolicyFixture(t)
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	exec := func(q string) {
		t.Helper()
		if _, err := tx.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into b_groupperm(group_id,sys_directory_id,permission) values(1,170910,19),(1,170911,19),(1,170912,19)
		on conflict(group_id,sys_directory_id) do update set permission=excluded.permission;
		insert into sys_org(id,sys_client_id,parent_org_id,name) values(8161,1,1,'O3报表分部');
		update xhsky_user set sys_org_id=8161 where id=1;
		delete from b_security_admin where user_id=1;
		insert into re_v_cxtab(id,ownerid,sys_client_id,sys_org_id,name,re_cxtab_category_id,sys_processqueue_id,sys_table_id)
		values(987831,1,1,8161,'O3报表',(select id from re_v_cxtab_category where name='客户关系分析'),120250,10010);
		insert into re_cxtab_sql(re_cxtab_id,sys_client_id,sys_org_id,insert_sql) values(987831,1,8161,'旧SQL');
		insert into re_cxtab_dexp(re_cxtab_id,sys_client_id,sys_org_id,e_sql) values(987831,1,1,'旧包')`)
	count := func(want int) {
		t.Helper()
		var n int
		if err := tx.QueryRow(ctx, `select (select count(*) from re_cxtab_sql where re_cxtab_id=987831)
		+(select count(*) from re_cxtab_dexp where re_cxtab_id=987831)`).Scan(&n); err != nil || n != want {
			t.Fatal(n, err)
		}
	}
	if err := a.reportClearPackages(r, tx, 987831); err == nil || !strings.Contains(err.Error(), "生成包") {
		t.Fatal("clear", err)
	}
	count(2)
	if _, err := a.reportPackage(r, tx, 987831, report.DefinitionView{}, true); err == nil || !strings.Contains(err.Error(), "生成包") {
		t.Fatal("generate", err)
	}
	count(2)
	exec("update re_cxtab_dexp set sys_org_id=8161 where re_cxtab_id=987831")
	if _, err := a.reportPackage(r, tx, 987831, report.DefinitionView{}, true); err != nil {
		t.Fatal(err)
	}
	count(2)
	if err := a.reportClearPackages(r, tx, 987831); err != nil {
		t.Fatal(err)
	}
	count(0)
}

func TestImageCleanupFirstInstanceOrganization(t *testing.T) {
	a, r, tx := organizationPolicyFixture(t)
	ctx := r.Context()
	// A preceding scheduler test may have run this fixed system instance.
	// Recreate only its first-start state inside the rollback-only fixture.
	if _, err := tx.Exec(ctx, `delete from sys_pinstance_log where sys_pinstance_id=185600;
		delete from xhsky_c_job_log where run_id in(select id from xhsky_c_job_run where instance_id=185600);
		delete from xhsky_c_job_attempt where run_id in(select id from xhsky_c_job_run where instance_id=185600);
		delete from xhsky_c_job_run where instance_id=185600;
		delete from sys_pinstance where id=185600;
		insert into sys_org(id,name,sys_client_id,issummary) values(8162,'O3图片任务',1,'Y');
		update xhsky_user set sys_org_id=8162 where id=1`); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureImageCleanupSchedule(ctx); err == nil || !strings.Contains(err.Error(), "非汇总组织") {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, "select count(*) from sys_pinstance where id=$1", imageCleanupQueue).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	if _, err := tx.Exec(ctx, "update sys_org set issummary='N' where id=8162"); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureImageCleanupSchedule(ctx); err != nil {
		t.Fatal(err)
	}
	var org int64
	if err := tx.QueryRow(ctx, "select sys_org_id from sys_pinstance where id=$1 and sys_user_id=1 and sys_client_id=1",
		imageCleanupQueue).Scan(&org); err != nil || org != 8162 {
		t.Fatal(org, err)
	}
}

func TestSystemSavePinnedOrganizationRegistry(t *testing.T) {
	a, r, tx := organizationPolicyFixture(t)
	ctx := system.WithTx(r.Context(), tx)
	const key = "o3_note"
	if _, err := tx.Exec(ctx, `alter table public.sys_process add column o3_note text;
		insert into public.sys_column(sys_table_id,dbname,description,coltype,mask,modifiable,isactive,obtainmanner,nullable)
		select id,'O3_NOTE','O3测试列','varchar2(100)','1111111111','Y','Y','byPage','Y' from sys_table where name='SYS_PROCESS'`); err != nil {
		t.Fatal(err)
	}
	testutil.PublishMetadata(t, tx)
	if meta.Current().HasColumn("sys_process", key) {
		t.Fatal("fixture needs a stale process registry")
	}
	sub, err := a.System.ResolveSubject(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	var id, version int64
	if err = tx.QueryRow(ctx, "insert into sys_process(name,sys_client_id,sys_org_id) values('O3事务注册表',1,1) returning id,version").Scan(&id,
		&version); err != nil {
		t.Fatal(err)
	}
	if _, err = a.System.Save(ctx, sub, "sys_process", id, map[string]any{"version": version, key: "已保存"}); err != nil {
		t.Fatal(err)
	}
	var value string
	if err = tx.QueryRow(ctx, "select o3_note from sys_process where id=$1", id).Scan(&value); err != nil || value != "已保存" {
		t.Fatal(value, err)
	}
}

func TestSharedColumnGradeOrganization(t *testing.T) {
	a, r, tx := organizationPolicyFixture(t)
	ctx := r.Context()
	var col int64
	if err := tx.QueryRow(ctx, "select id from sys_column where sys_table_id=10008 and dbname='DESCRIPTION'").Scan(&col); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `update sys_column set props='{"keep":1,"sgrade":3}' where id=$1`, col); err != nil {
		t.Fatal(err)
	}
	m, err := a.model(ctx, "sys_columnsgrade")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.secureModel(r, m); err != nil {
		t.Fatal(err)
	}
	id, err := a.saveWithinTx(r, tx, m, 0, map[string]any{"sys_table_id": 10008, "sys_column_id": col, "sgrade": 5}, nil, 0, mutationOptions{})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		var shared int
		if err := tx.QueryRow(ctx, "select (props::jsonb->>'sgrade')::int from sys_column where id=$1", col).Scan(&shared); err != nil || shared != want {
			t.Fatal(shared, err)
		}
	}
	check(3)
	for _, org := range []any{nil, 1} {
		if _, err := a.saveWithinTx(r, tx, m, id, map[string]any{"sys_org_id": org, "sgrade": 7}, nil, 0, mutationOptions{}); err != nil {
			t.Fatal(err)
		}
		check(3)
	}
	if _, err := tx.Exec(ctx, "update sys_columnsgrade set sys_client_id=null,sys_org_id='0' where id=$1", id); err != nil {
		t.Fatal(err)
	}
	if _, err := a.saveWithinTx(r, tx, m, id, map[string]any{"sgrade": 9}, nil, 0, mutationOptions{}); err != nil {
		t.Fatal(err)
	}
	check(9)
	if _, err := tx.Exec(ctx, "delete from b_security_admin where user_id=1"); err != nil {
		t.Fatal(err)
	}
	if err := a.legacyCallback(r, tx, m.Name, "AM", id); err == nil {
		t.Fatal("global callback accepted without permission.manage")
	}
	check(9)
}
