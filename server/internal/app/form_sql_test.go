package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/security"
)

func TestSelfServiceFormSQL(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	const name = "t_u1_visit"
	values := func(name string) map[string]any {
		return map[string]any{"name": name, "description": "访问记录", "sys_tablecategory_id": 100, "mask": "AMQ"}
	}
	for _, bad := range []string{"UPPER", "9abc", "a-b", "sys_visit", "au_visit", "re_visit", strings.Repeat("a", 64), "xhsky_session", "sys_users", "sys_table"} {
		c.json("POST", "/data/sys_table", values(bad), 422, nil)
	}
	c.json("POST", "/data/sys_table", values("crm_contact"), 409, nil)
	// A second same-tenant membership and even a malformed cross-tenant membership
	// exercise the creator grant independently from the directory's existing admin group.
	var own, foreign, inactive int64
	for _, group := range []struct {
		tenant int
		active bool
		id     *int64
	}{{1, true, &own}, {998, true, &foreign}, {1, false, &inactive}} {
		if err := c.db.QueryRow(ctx, `insert into xhsky_group(name,sys_client_id,isactive)
			values('U1 permission fixture '||$1::bigint::text||$2::boolean::text,$1,$2) returning id`, group.tenant, group.active).Scan(group.id); err != nil {
			t.Fatal(err)
		}
		execSQL(t, c, "insert into xhsky_group_user(group_id,user_id) values($1,1)", *group.id)
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from xhsky_group_user where group_id in ($1,$2,$3)", own, foreign, inactive)
		execSQL(t, c, "delete from xhsky_group where id in ($1,$2,$3)", own, foreign, inactive)
	})
	// A legacy uppercase name can be retained. Altering a field mask must not
	// allow a different, reserved name into the editable definition.
	if err := catalog.ValidateSave(ctx, c.db, 1, "sys_table", 10010, map[string]any{"name": "SYS_TABLE"}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.ValidateSave(ctx, c.db, 1, "sys_table", 10010, map[string]any{"name": "sys_collision"}); err == nil {
		t.Fatal("accepted reserved replacement name")
	}
	parent := c.create("sys_table", values(name))
	var grants []int64
	if err := c.db.QueryRow(ctx, `select array_agg(p.group_id order by p.group_id) from b_groupperm p join sys_table t on`+
		` t.sys_directory_id=p.sys_directory_id where t.id=$1 and p.permission=31 and p.group_id in (1,$2,$3,$4)`, parent, own,
		foreign, inactive).Scan(&grants); err != nil || len(grants) != 2 || grants[0] != 1 || grants[1] != own {
		t.Fatal(grants, err)
	}
	path := "/forms/" + parent + "/table-sql"
	var s formSQLState
	get := func() { c.json("GET", path, nil, 200, &s) }
	generate := func(source string) { c.json("POST", path+"/generate", map[string]string{"source": source}, 200, &s) }
	execute := func(sql string, code int) {
		var result any
		if code == 200 {
			result = &s
		}
		c.json("POST", path+"/execute", map[string]string{"sql_create": sql}, code, result)
	}
	get()
	if s.State != "table_missing" || s.Operation != "create_table" || s.RowID != 0 || !s.Menu.MenuItem || !s.Menu.Active ||
		!s.Menu.CategoryActive || !s.Menu.SubsystemActive || !s.Menu.QueryMask || !s.Menu.CreatorGroupRead || s.Menu.Published || s.Menu.PhysicalReady {
		t.Fatalf("new form: %+v", s)
	}
	execSQL(t, c, "update sys_table set ismenuobj='N',mask='AM' where id=$1", parent)
	get()
	if s.Menu.MenuItem || s.Menu.QueryMask {
		t.Fatal(s.Menu)
	}
	execSQL(t, c, "update sys_table set ismenuobj='Y',mask='AMQ' where id=$1", parent)
	generate("R")
	if s.State != "ready" || !s.CanExecute || s.StatementCount != 1 || !strings.Contains(s.SQL, `PRIMARY KEY ("id")`) || !strings.Contains(s.SQL,
		`FOREIGN KEY ("sys_org_id")`) {
		t.Fatalf("preview: %+v", s)
	}
	execute(s.SQL+" ", 409)
	// A normal user with ordinary table maintenance permissions can still generate and view.
	execSQL(t, c, "delete from b_security_admin where user_id=1")
	t.Cleanup(func() { execSQL(t, c, "insert into b_security_admin(user_id) values(1) on conflict do nothing") })
	generate("R")
	if s.SecurityAdmin || s.CanExecute {
		t.Fatal(s)
	}
	execute(s.SQL, 403)
	c.json("POST", "/data/sys_table", values("u1_denied"), 403, nil)
	c.json("PATCH", "/data/sys_table/"+parent, map[string]string{"description": "无权修改"}, 403, nil)
	c.json("POST", "/data/sys_column?parent_table=sys_table&parent_id="+parent, map[string]string{"dbname": "allowed_name", "description": "字段",
		"coltype": "NUMBER(10)", "show_comments": "N"}, 403, nil)
	execSQL(t, c, "insert into b_security_admin(user_id) values(1)")
	get()
	execute(s.SQL, 200)
	t.Cleanup(func() { execSQL(t, c, "drop table if exists t_u1_visit") })
	if s.State != "in_sync" || s.Menu.Published || !s.Menu.PhysicalReady || s.CanExecute || s.LastExecution == nil || !s.LastExecution.Success ||
		s.LastExecution.StatementCount != 1 || s.LastExecution.ActorID != 1 {
		t.Fatalf("after create: %+v", s)
	}
	var err error
	reload := func() { c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}, 200, nil) }
	reload()
	get()
	if !s.Menu.Published {
		t.Fatalf("published: %+v", s)
	}
	if !strings.Contains(c.send("GET", "/menu", nil).Body.String(), name) {
		t.Fatal("published form absent from creator menu")
	}
	var record map[string]any
	c.json("POST", "/data/"+name, map[string]any{}, 201, &record)
	recordPath := "/data/" + name + "/" + str(record["id"])
	c.json("GET", recordPath, nil, 200, nil)
	var tenant, org int64
	if err = c.db.QueryRow(ctx, "select sys_client_id,sys_org_id from t_u1_visit where id=$1", record["id"]).Scan(&tenant, &org); err != nil ||
		tenant != 1 || org != 1 {
		t.Fatal(tenant, org, err)
	}
	execSQL(t, c, "update t_u1_visit set sys_client_id=998 where id=$1", record["id"])
	c.json("GET", recordPath, nil, 404, nil)
	var outside int64
	if err = c.db.QueryRow(ctx, "insert into sys_org(name,sys_client_id) values('U1 other root',1) returning id").Scan(&outside); err != nil {
		t.Fatal(err)
	}
	execSQL(t, c, "update t_u1_visit set sys_client_id=1,sys_org_id=$1 where id=$2", outside, record["id"])
	c.json("GET", recordPath, nil, 404, nil)
	execSQL(t, c, "update t_u1_visit set sys_org_id=$1 where id=$2", org, record["id"])
	execSQL(t, c, "delete from sys_org where id=$1", outside)

	fieldPath := "/data/sys_column?parent_table=sys_table&parent_id=" + parent
	column := func(key string) map[string]any {
		return map[string]any{"dbname": key, "description": "结果", "coltype": "VARCHAR2(20)", "show_comments": "N", "mask": "1111111111",
			"nullable": "N", "obtainmanner": "byPage", "defaultvalue": "例'一"}
	}
	for _, bad := range []string{"SYS_TEST", "au_sample", "Re_One", "password_hash", strings.Repeat("a", 64), "Re_One;NAME"} {
		c.json("POST", fieldPath, column(bad), 422, nil)
	}
	c.json("POST", fieldPath, column("visit_result"), 201, nil)
	c.json("POST", fieldPath, column("VISIT_RESULT"), 409, nil)
	generate("R")
	first := s.SQL
	if s.State != "missing_columns" || len(s.Fields) != 1 || !strings.Contains(first, `ADD COLUMN "visit_result" character varying(20) DEFAULT '例''一'`) ||
		strings.Contains(first, "NOT NULL") {
		t.Fatal(s)
	}
	c.json("POST", fieldPath, column("visit_note"), 201, nil)
	get()
	if s.State != "stale" || s.Operation != "add_columns" || s.CanExecute || s.Menu.Published {
		t.Fatal(s)
	}
	execute(first, 409)
	generate("S")
	if s.Source != "S" || s.CanExecute || !strings.HasPrefix(s.SQL, "CREATE TABLE") {
		t.Fatal(s)
	}
	execute(s.SQL, 409)
	// The second new column has an invalid date literal. The first ADD must roll back too.
	execSQL(t, c, "update sys_column set coltype='DATE',defaultvalue='invalid date' where sys_table_id=$1 and lower(dbname)='visit_note'", parent)
	generate("R")
	execute(s.SQL, 422)
	get()
	if s.State != "failed" || s.Operation != "add_columns" || len(s.Fields) != 2 || s.Error == "" {
		t.Fatal(s)
	}
	var recorded bool
	if err = c.db.QueryRow(ctx, `select exists(select 1 from b_audit a join sys_tablesql q on q.sys_table_id=a.target_id where`+
		` a.operation='table_sql.execute' and a.target_id=$1 and a.actor_id=1 and a.details->>'sql'=q.sql_create and strpos(q.sql_log`+
		`,q.execution_error)>0 and q.execution_error is not null)`, parent).Scan(&recorded); err != nil || !recorded {
		t.Fatal(recorded, err)
	}
	execSQL(t, c, "update sys_column set defaultvalue='current_date' where sys_table_id=$1 and lower(dbname)='visit_note'", parent)
	generate("R")
	execute(s.SQL, 200)
	if !s.Menu.PhysicalReady || s.Menu.Published {
		t.Fatal(s)
	}
	reload()
	get()
	if !s.Menu.Published || !s.Menu.PhysicalReady {
		t.Fatal(s.Menu)
	}
	c.json("GET", recordPath, nil, 200, &record)
	if record["visit_result"] != "例'一" {
		t.Fatalf("published column/default: %v", record["visit_result"])
	}

}

func TestSelfServiceSystemFormSQL(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	makeField := func(key string) map[string]any {
		return map[string]any{"dbname": key, "description": "扩展字段", "coltype": "NUMBER(12,2)", "show_comments": "N", "mask": "1111111111"}
	}
	var s formSQLState
	for _, name := range []string{"sys_users", "sys_groups", "sys_syscommand", "sys_v_param"} {
		var parent string
		if err := c.db.QueryRow(ctx, "select id::text from sys_table where lower(name)=$1", name).Scan(&parent); err != nil {
			t.Fatal(err)
		}
		path := "/forms/" + parent + "/table-sql"
		c.json("GET", path, nil, 200, &s)
		if s.State != "unsupported" || s.CanExecute || s.CanGenerate || s.CanInspect {
			t.Fatal(name, s)
		}
		c.json("POST", path+"/generate", map[string]string{"source": "R"}, 422, nil)
		c.json("POST", path+"/execute", map[string]string{"sql_create": "x"}, 422, nil)
		c.json("POST", "/data/sys_column?parent_table=sys_table&parent_id="+parent, makeField("extra_field"), 422, nil)
		c.json("POST", path+"/generate", map[string]string{"source": "S"}, 422, nil)
	}
	// An old or imported forbidden registration must be denied independently of creation validation.
	var blocked string
	if err := c.db.QueryRow(ctx, `insert into sys_table(name,description,isactive,mask,sys_tablecategory_id,xhsky_layouts)
		values('XHSKY_SESSION','U1 protected','Y','Q',100,'[]') returning id::text`).Scan(&blocked); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "delete from sys_table where id=$1", blocked) })
	path := "/forms/" + blocked + "/table-sql"
	c.json("GET", path, nil, 200, &s)
	if s.State != "protected" || s.CanGenerate || s.CanExecute || s.CanInspect {
		t.Fatal(s)
	}
	for _, source := range []string{"R", "S"} {
		c.json("POST", path+"/generate", map[string]string{"source": source}, 403, nil)
	}
	c.json("POST", path+"/execute", map[string]string{"sql_create": "x"}, 403, nil)
	c.json("POST", "/data/sys_column?parent_table=sys_table&parent_id="+blocked, makeField("extra_field"), 403, nil)

	const parent = "187801"
	path = "/forms/" + parent + "/table-sql"
	field := makeField("u1_extra")
	var row map[string]any
	c.json("POST", "/data/sys_column?parent_table=sys_table&parent_id="+parent, field, 201, &row)
	t.Cleanup(func() { execSQL(t, c, "delete from sys_column where id=$1", row["id"]) })
	c.json("POST", path+"/generate", map[string]string{"source": "R"}, 200, &s)
	t.Cleanup(func() { execSQL(t, c, "delete from sys_tablesql where sys_table_id=$1", parent) })
	if s.StatementCount != 1 || s.SQL != "ALTER TABLE \"public\".\"sys_announcement\"\n  ADD COLUMN \"u1_extra\" numeric(12,2);" {
		t.Fatal(s)
	}
	c.json("POST", path+"/execute", map[string]string{"sql_create": s.SQL}, 200, &s)
	t.Cleanup(func() { execSQL(t, c, "alter table sys_announcement drop column u1_extra") })
	// Bypass the registration hook to exercise the independent generator check.
	execSQL(t, c, "update sys_column set dbname='PASSWORD_HASH' where id=$1", row["id"])
	c.json("POST", path+"/generate", map[string]string{"source": "R"}, 422, nil)
	c.json("POST", path+"/execute", map[string]string{"sql_create": s.SQL}, 422, nil)
}

func TestSelfServiceFormRename(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	parent := c.create("sys_table", map[string]any{"name": "f3_original", "description": "表名保护", "sys_tablecategory_id": 100, "mask": "AMQ"})
	id, err := strconv.ParseInt(parent, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	validate := func(name string) error {
		return catalog.ValidateSave(context.Background(), c.db, 1, "sys_table", id, map[string]any{"name": name})
	}
	rejectRename := func() {
		t.Helper()
		var conflict *security.Error
		if err := validate("f3_renamed"); !errors.As(err, &conflict) || conflict.Status != 409 || !strings.Contains(err.Error(), "需要迁移") {
			t.Fatalf("expected migration conflict, got %v", err)
		}
	}
	if err := validate("f3_renamed"); err != nil {
		t.Fatalf("unused draft name: %v", err)
	}
	path := "/forms/" + parent + "/table-sql"
	var preview formSQLState
	c.json("POST", path+"/generate", map[string]string{"source": "R"}, 200, &preview)
	c.json("POST", path+"/execute", map[string]string{"sql_create": preview.SQL}, 200, nil)
	t.Cleanup(func() { execSQL(t, c, "drop table if exists f3_original, f3_renamed") })
	rejectRename() // Created but never published.
	if err := validate("F3_ORIGINAL"); err != nil {
		t.Fatal(err)
	}
	publishMetadata(t, c)
	execSQL(t, c, "alter table f3_original rename to f3_renamed")
	rejectRename() // Published, even though the old physical name is gone.
	execSQL(t, c, "update public.sys_table set name='f3_renamed' where id=$1", id)
	result := c.send("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true})
	if result.Code != 422 || !strings.Contains(result.Body.String(), "变更物理表名需要迁移") {
		t.Fatalf("publication accepted an out-of-band rename: %d %s", result.Code, result.Body)
	}
	var live string
	err = c.db.QueryRow(context.Background(), "select lower(name) from xhsky_meta_runtime.sys_table where id=$1", id).Scan(&live)
	if err != nil || live != "f3_original" {
		t.Fatalf("published name %q: %v", live, err)
	}
}

func TestSelfServiceUnbuiltDraftRenameAfterPublication(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	// Publish an unrelated configuration edit that also lets this test use the normal name editor.
	var mask, modifiable string
	const nameField = " where sys_table_id=10010 and dbname='NAME'"
	if err := c.db.QueryRow(ctx, "select mask,modifiable from sys_column"+nameField).Scan(&mask, &modifiable); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_column set mask=$1,modifiable=$2"+nameField, mask, modifiable)
		publishMetadata(t, c)
	})
	parent := c.create("sys_table", map[string]any{
		"name": "f3_unbuilt", "description": "停用草稿", "sys_tablecategory_id": 100, "mask": "AMQ",
	})
	execSQL(t, c, "update sys_table set isactive='N' where id=$1", parent)
	execSQL(t, c, "update sys_column set mask='1111111111',modifiable='Y'"+nameField)
	reload := func() { c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}, 200, nil) }
	checkDraft := func(name string) {
		t.Helper()
		var projected string
		var unbuilt, recorded bool
		err := c.db.QueryRow(ctx, `select lower(name),to_regclass(format('public.%I',lower(name))) is null,
			exists(select from public.xhsky_form_sharing_history where sys_table_id=$1)
			from xhsky_meta_runtime.sys_table where id=$1 and isactive='N'`, parent).Scan(&projected, &unbuilt, &recorded)
		if err != nil || projected != name || !unbuilt || recorded {
			t.Fatalf("draft %q: projection=%q unbuilt=%t registered=%t err=%v", name, projected, unbuilt, recorded, err)
		}
	}
	reload()
	checkDraft("f3_unbuilt")
	c.json("PATCH", "/data/sys_table/"+parent, map[string]string{"name": "f3_unbuilt_renamed"}, 200, nil)
	reload()
	checkDraft("f3_unbuilt_renamed")
	// Storage can appear after the snapshot, before the form is first registered.
	execSQL(t, c, "create table f3_unbuilt_renamed(note text)")
	t.Cleanup(func() { execSQL(t, c, "drop table f3_unbuilt_renamed") })
	c.json("PATCH", "/data/sys_table/"+parent, map[string]string{"name": "f3_another"}, 409, nil)
	execSQL(t, c, "update public.sys_table set name='f3_another' where id=$1", parent)
	result := c.send("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true})
	if result.Code != 422 || !strings.Contains(result.Body.String(), "变更物理表名需要迁移") {
		t.Fatalf("expected existing physical name to block publication: %d %s", result.Code, result.Body)
	}
}

func TestSelfServiceFieldChains(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	field := func(key string) map[string]any {
		return map[string]any{"dbname": key, "description": "关联显示", "coltype": "number(10)", "show_comments": "N", "mask": "1111111111"}
	}
	const view = "/data/sys_column?parent_table=sys_table&parent_id=10085"  // SYS_USERS
	const form = "/data/sys_column?parent_table=sys_table&parent_id=187801" // SYS_ANNOUNCEMENT
	var valid, invalid map[string]any
	c.json("POST", form, field("OWNERID;SYS_ORG_ID"), 201, &valid)
	c.cleanup("sys_column", str(valid["id"]))
	c.json("POST", form, field("ownerid;sys_org_id"), 409, nil)
	spacer := field("(F3.ID+1)")
	spacer["displaytype"] = "hr"
	spacer["mask"] = "0010011001"
	var display map[string]any
	c.json("POST", view, spacer, 201, &display)
	c.cleanup("sys_column", str(display["id"]))
	publishMetadata(t, c)
	c.json("POST", view, field("SYS_ORG_ID;NAME"), 422, nil)
	c.json("POST", view, field("F3_UNKNOWN;NAME"), 201, &invalid)
	c.cleanup("sys_column", str(invalid["id"]))
	result := c.send("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true})
	if result.Code != 422 || !strings.Contains(result.Body.String(), "关联字段链不存在：F3_UNKNOWN") {
		t.Fatalf("expected chain validation at publication: %d %s", result.Code, result.Body)
	}
}

func TestSelfServiceRequiredIsolation(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	parent := c.create("sys_table", map[string]any{"name": "u1_required", "description": "隔离列检查", "sys_tablecategory_id": 100, "mask": "AMDQ"})
	path := "/forms/" + parent + "/table-sql"
	var valid formSQLState
	c.json("POST", path+"/generate", map[string]string{"source": "R"}, 200, &valid)
	// All remaining declared columns exist. There is no earlier publication
	// to tell the validator that the missing column should have been retained.
	execSQL(t, c, `create table u1_required(id bigint primary key, ownerid bigint, modifierid bigint,
		creationdate timestamptz, modifieddate timestamptz, isactive char(1), sys_client_id bigint)`)
	t.Cleanup(func() { execSQL(t, c, "drop table u1_required") })
	checkRejected := func(keys ...string) {
		t.Helper()
		var state formSQLState
		c.json("GET", path, nil, 200, &state)
		if state.CanGenerate || state.CanInspect || state.CanExecute || state.Menu.PhysicalReady {
			t.Fatal(state)
		}
		for _, request := range []struct {
			path string
			body any
		}{
			{path + "/generate", map[string]string{"source": "R"}},
			{path + "/generate", map[string]string{"source": "S"}},
			{path + "/execute", map[string]string{"sql_create": valid.SQL}},
			{"/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}},
		} {
			r := c.send("POST", request.path, request.body)
			for _, key := range keys {
				if r.Code != 422 || !strings.Contains(r.Body.String(), key) {
					t.Fatalf("%s: %d %s", request.path, r.Code, r.Body.String())
				}
			}
		}
	}
	execSQL(t, c, "update sys_column set isactive='N' where sys_table_id=$1 and lower(dbname)='sys_org_id'", parent)
	checkRejected("sys_org_id")
	execSQL(t, c, "update sys_column set isactive='Y' where sys_table_id=$1 and lower(dbname)='sys_org_id'", parent)
	execSQL(t, c, "alter table u1_required add column sys_org_id bigint, drop column sys_client_id")
	execSQL(t, c, "delete from sys_column where sys_table_id=$1 and lower(dbname)='sys_client_id'", parent)
	checkRejected("sys_client_id")
	execSQL(t, c, "alter table u1_required drop column sys_org_id")
	execSQL(t, c, "delete from sys_column where sys_table_id=$1 and lower(dbname)='sys_org_id'", parent)
	checkRejected("sys_client_id", "sys_org_id")
}

func TestSelfServiceReferenceDeletePermissions(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	makeForm := func(name string) string {
		return c.create("sys_table", map[string]any{"name": name, "description": name, "sys_tablecategory_id": 100, "mask": "AMDQ"})
	}
	createTable := func(id, name string) string {
		t.Helper()
		path := "/forms/" + id + "/table-sql"
		var s formSQLState
		c.json("POST", path+"/generate", map[string]string{"source": "R"}, 200, &s)
		sql := s.SQL
		c.json("POST", path+"/execute", map[string]string{"sql_create": sql}, 200, nil)
		t.Cleanup(func() { execSQL(t, c, "drop table "+sqlTableName(name)) })
		return sql
	}
	parent := makeForm("u1_ref_target")
	createTable(parent, "u1_ref_target")
	child := makeForm("u1_ref_child")
	for _, f := range []struct{ key, action string }{{"cascade_ref", "CASCASE"}, {"clear_ref", "SETNULL"}} {
		execSQL(t, c, `insert into sys_column(sys_table_id,dbname,description,coltype,mask,isactive,nullable,ref_column_id,ondelete)
			select $1,$2,$2,'NUMBER(10)','1111111111','Y','Y',pk_column_id,$3 from sys_table where id=$4`, child, f.key, f.action, parent)
	}
	sql := createTable(child, "u1_ref_child")
	if strings.Contains(sql, " ON DELETE CASCADE") || strings.Contains(sql, " ON DELETE SET NULL") {
		t.Fatal(sql)
	}
	var safe bool
	if err := c.db.QueryRow(context.Background(), `select count(*)=2 and bool_and(confdeltype='a') from pg_constraint
		where conrelid='u1_ref_child'::regclass and confrelid='u1_ref_target'::regclass`).Scan(&safe); err != nil || !safe {
		t.Fatal(safe, err)
	}
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}, 200, nil)
	execSQL(t, c, "insert into u1_ref_target(id,sys_org_id,sys_client_id) values(1,1,1),(2,1,1)")
	execSQL(t, c, "insert into u1_ref_child(id,cascade_ref,clear_ref,sys_org_id,sys_client_id) values(1,1,null,1,1),(2,null,2,1,1)")
	grant := func(mask int) {
		execSQL(t, c, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=(select sys_directory_id from sys_table where id=$2)", mask, child)
	}
	execSQL(t, c, "delete from b_security_admin where user_id=1")
	t.Cleanup(func() { execSQL(t, c, "insert into b_security_admin(user_id) values(1)") })
	grant(1)
	for _, id := range []string{"1", "2"} {
		var denied map[string]string
		c.json("DELETE", "/data/u1_ref_target/"+id, nil, 403, &denied)
		if !strings.Contains(denied["error"], "u1_ref_child") {
			t.Fatal(denied)
		}
	}
	var intact bool
	if err := c.db.QueryRow(context.Background(), `select (select count(*)=2 from u1_ref_target) and count(cascade_ref)=1 and count(clear_ref)=1`+
		` from u1_ref_child`).Scan(&intact); err != nil || !intact {
		t.Fatal(intact, err)
	}
	grant(31)
	// A table grant covers the first referring row. The second row belongs
	// to another tenant, so the entire linked delete must still roll back.
	execSQL(t, c, "insert into u1_ref_child(id,cascade_ref,sys_org_id,sys_client_id) values(3,1,1,998)")
	c.json("DELETE", "/data/u1_ref_target/1", nil, 403, nil)
	if err := c.db.QueryRow(context.Background(), "select count(*)=2 from u1_ref_child where cascade_ref=1").Scan(&intact); err != nil || !intact {
		t.Fatal(intact, err)
	}
	execSQL(t, c, "update u1_ref_child set sys_client_id=1 where id=3")
	for _, id := range []string{"1", "2"} {
		c.json("DELETE", "/data/u1_ref_target/"+id, nil, 200, nil)
	}
	if err := c.db.QueryRow(context.Background(), "select count(*)=1 and count(clear_ref)=0 from u1_ref_child").Scan(&intact); err != nil || !intact {
		t.Fatal(intact, err)
	}
}

func TestSelfServiceInheritedDirectoryStatus(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	// The seeded SYS_TABLE -> SYS_TABLESQL relation provides a valid published
	// parent/child path. Change only the parent's binding after publication.
	var old, alternate int64
	ctx := context.Background()
	if err := c.db.QueryRow(ctx, "select sys_directory_id from sys_table where id=10010").Scan(&old); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, `select d.id from sys_directory d join b_groupperm p on p.sys_directory_id=d.id where p.group_id=1 and`+
		` p.permission&1=1 and d.isactive='Y' and d.id<>$1 limit 1`, old).Scan(&alternate); err != nil {
		t.Fatal(err)
	}
	var childDir, owner *int64
	if err := c.db.QueryRow(ctx, "select sys_directory_id,ownerid from sys_table where id=10101").Scan(&childDir, &owner); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_table set sys_directory_id=$1,ownerid=$2 where id=10101", childDir, owner)
		publishMetadata(t, c)
	})
	execSQL(t, c, "update sys_table set sys_directory_id=null,ownerid=1 where id=10101")
	cleanupDir := func() { execSQL(t, c, "update sys_table set sys_directory_id=$1 where id=10010", old) }
	t.Cleanup(cleanupDir)
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}, 200, nil)
	var state formSQLState
	get := func() { c.json("GET", "/forms/10101/table-sql", nil, 200, &state) }
	get()
	if !state.Menu.Published || !state.Menu.CreatorGroupRead {
		t.Fatal(state.Menu)
	}
	execSQL(t, c, "update sys_table set sys_directory_id=$1 where id=10010", alternate)
	get()
	if state.Menu.Published || !state.Menu.CreatorGroupRead {
		t.Fatal(state.Menu)
	}
	cleanupDir()
	get()
	if !state.Menu.Published {
		t.Fatal(state.Menu)
	}
}

func TestSelfServiceUnsupportedSavedPreview(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	execSQL(t, c, "update sys_column set mask='1111011001' where id=1461")
	t.Cleanup(func() { execSQL(t, c, "update sys_column set mask='0000000000' where id=1461"); publishMetadata(t, c) })
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}, 200, nil)
	var row map[string]any
	const parent = "?parent_table=sys_table&parent_id=10085"
	init := c.send("POST", "/data/sys_tablesql/initialize"+parent, nil)
	if init.Code != 200 && init.Code != 201 {
		t.Fatal(init.Code, init.Body.String())
	}
	if err := decodeTest(init.Body.Bytes(), &row); err != nil {
		t.Fatal(err)
	}
	id := str(row["id"])
	if init.Code == 201 {
		t.Cleanup(func() { execSQL(t, c, "delete from sys_tablesql where id=$1", id) })
	}
	for _, source := range []string{"S", "R"} {
		var rejected map[string]string
		c.json("PATCH", "/data/sys_tablesql/"+id+parent, map[string]string{"sqlaction": source}, 422, &rejected)
		if !strings.Contains(rejected["error"], "仅普通物理表") {
			t.Fatal(rejected)
		}
	}
}
