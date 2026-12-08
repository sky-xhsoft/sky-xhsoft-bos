package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
	"xh-sky/server/internal/testfixtures"

	"xh-sky/server/internal/store"
)

// Z batch 1: SYS_TABLE callbacks ported from Oracle (migration 0801).
func TestLegacyCallbacks(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Fatal("DATABASE_URL required; run make test against xhsky_test")
	}
	ctx := context.Background()
	db, e := store.Open(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var dbname string
	_ = db.QueryRow(ctx, "select current_database()").Scan(&dbname)
	if !store.IsTestDatabase(dbname) {
		t.Fatal("integration tests only run on xhsky_test or an isolated suffix")
	}
	cwd, _ := os.Getwd()
	if e = os.Chdir("../.."); e != nil {
		t.Fatal(e)
	}
	defer os.Chdir(cwd)
	if e = store.Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	if e = testfixtures.Install(ctx, db); e != nil {
		t.Fatal(e)
	}
	a := New(db)
	var cookie *http.Cookie
	var csrf string
	call := func(method, path string, body any) (int, map[string]any) {
		t.Helper()
		var b []byte
		if body != nil {
			b, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, "/api"+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
			req.Header.Set("X-XHSKY-CSRF", csrf)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		var out map[string]any
		if w.Body.Len() > 0 && w.Body.Bytes()[0] == '{' {
			_ = json.Unmarshal(w.Body.Bytes(), &out)
		}
		if path == "/login" && w.Code == 200 {
			cookie = w.Result().Cookies()[0]
			csrf = out["csrf"].(string)
		}
		return w.Code, out
	}
	must := func(method, path string, body any, status int) map[string]any {
		t.Helper()
		code, out := call(method, path, body)
		if code != status {
			t.Fatalf("%s %s: want %d got %d: %v", method, path, status, code, out)
		}
		return out
	}
	must("POST", "/login", map[string]any{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")}, 200)
	stamp := fmt.Sprint(time.Now().UnixNano() % 1_000_000_000)
	scalar := func(q string, args ...any) int64 {
		t.Helper()
		var n int64
		if err := db.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(q, err)
		}
		return n
	}
	text := func(q string, args ...any) string {
		t.Helper()
		var s *string
		if err := db.QueryRow(ctx, q, args...).Scan(&s); err != nil {
			t.Fatal(q, err)
		}
		if s == nil {
			return "<null>"
		}
		return *s
	}

	t.Run("NameResolutionAndRegistration", func(t *testing.T) {
		for _, c := range []struct{ table, event, want string }{
			{"sys_sequence", "BD", "AD_SEQUENCE_BD"},
			{"sys_groups", "AM", "GROUPS_AM"},
			{"sys_columnsgrade", "AC", "AD_COLUMNSGRADE_AC"},
			{"sys_columnsgrade", "AM", "AD_COLUMNSGRADE_AC"},
			{"sys_table", "AC", "SYS_TABLE_AC"},
			{"sys_table", "AM", "SYS_TABLE_AM"},
			{"sys_table", "BD", "SYS_TABLE_BD"},
			{"sys_users", "AC", "USERS_AC"},
			{"sys_column", "AM", "AD_COLUMN_AM"},
			{"sys_limitvalue_group", "BD", "SYS_LIMITVALUE_GROUP_BD"},
			{"sys_processqueue", "AC", "<null>"}, // C service rules: stays disabled
		} {
			if got := text("select xhsky_legacy.callback_name($1,$2)", c.table, c.event); got != c.want {
				t.Fatalf("%s %s: want %s got %s", c.table, c.event, c.want, got)
			}
		}
		// Version suffixes select a version; the routine name is the prefix.
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, "update sys_table set trig_am='GROUPS_AM 2' where id=10057"); err != nil {
			t.Fatal(err)
		}
		var name string
		if err = tx.QueryRow(ctx, "select xhsky_legacy.callback_name('sys_groups','AM')").Scan(&name); err != nil || name != "GROUPS_AM" {
			t.Fatal("version suffix", name, err)
		}
		// Enabling an event whose routine is not ported is rejected.
		_, err = tx.Exec(ctx, "update sys_table set has_trig_ac='Y' where id=12237")
		if err == nil || !strings.Contains(err.Error(), "AD_PROCESSQUEUE_AC 尚未移植") {
			t.Fatal("unregistered callback accepted", err)
		}
	})
	t.Run("UnregisteredThroughAPI", func(t *testing.T) {
		code, out := call("PATCH", "/data/sys_table/12237", map[string]any{"has_trig_ac": "Y"})
		if code != 422 || !strings.Contains(fmt.Sprint(out), "尚未移植") {
			t.Fatal("API enabled an unported callback", code, out)
		}
		if text("select has_trig_ac from sys_table where id=12237") != "N" {
			t.Fatal("rejected change persisted")
		}
	})

	t.Run("AD_LIMITVALUE_GROUP_BD", func(t *testing.T) {
		grp := scalar("insert into sys_limitvalue_group(name,isactive) values($1,'Y') returning id", "ZGRP"+stamp)
		defer db.Exec(ctx, "delete from sys_limitvalue_group where id=$1", grp)
		defer db.Exec(ctx, "delete from sys_limitvalue where sys_limitvalue_group_id=$1", grp)
		for i, v := range []string{"A", "B"} {
			if _, err := db.Exec(ctx, `insert into sys_limitvalue(sys_limitvalue_group_id,value,description,orderno,isactive)
  values($1,$2,$2,$3,'Y')`, grp, v, i+1); err != nil {
				t.Fatal(err)
			}
		}
		col := scalar(`insert into sys_column(sys_table_id,description,dbname,coltype,nullable,sys_limitvalue_group_id,isactive)
  values(10008,'Z选项字段','Z_GRP_USE','CHAR(1)','Y',$1,'Y') returning id`, grp)
		defer db.Exec(ctx, "delete from sys_column where id=$1", col)
		code, out := call("DELETE", fmt.Sprintf("/data/sys_limitvalue_group/%d", grp), nil)
		if code != 409 || fmt.Sprint(out["error"]) != "选项组已被字段引用，不能删除：SYS_SEQUENCE.Z_GRP_USE" {
			t.Fatal("referenced group", code, out)
		}
		if scalar("select count(*) from sys_limitvalue where sys_limitvalue_group_id=$1", grp) != 2 {
			t.Fatal("failed callback must keep the values")
		}
		if _, err := db.Exec(ctx, "delete from sys_column where id=$1", col); err != nil {
			t.Fatal(err)
		}
		must("DELETE", fmt.Sprintf("/data/sys_limitvalue_group/%d", grp), nil, 200)
		if scalar("select count(*) from sys_limitvalue where sys_limitvalue_group_id=$1", grp) != 0 ||
			scalar("select count(*) from sys_limitvalue_group where id=$1", grp) != 0 {
			t.Fatal("group and its values must be deleted together")
		}
	})
	t.Run("Decisions", func(t *testing.T) {
		if text("select description||'/'||isdropdown from sys_table where name='SYS_PINSTANCE_LOG'") != "任务日志/Y" ||
			text("select customizeno from sys_table where name='SYS_MESSAGE'") != "GZL" ||
			text("select tab->>'label' from sys_table, jsonb_array_elements(xhsky_tabs) tab where name='SYS_PINSTANCE' and tab->>'table'='sys_pinstance_log'") != "任务日志" {
			t.Fatal("original labels not restored")
		}
		// Keys keep the new values and the column flags agree, so a column save does not reset them.
		if text("select (select dbname from sys_column where id=dk_column_id) from sys_table where id=10010") != "DESCRIPTION" ||
			scalar("select count(*) from sys_column where sys_table_id=10010 and isdk='Y'") != 1 {
			t.Fatal("dk flag")
		}
		must("PATCH", "/data/sys_column/127", map[string]any{"comments": "Z" + stamp}, 200)
		defer db.Exec(ctx, "update sys_column set comments=null where id=127")
		if scalar("select dk_column_id from sys_table where id=10010") != 127 {
			t.Fatal("column save reset the display key")
		}
	})

	t.Run("AD_SEQUENCE_BD", func(t *testing.T) {
		seq := number(must("POST", "/data/sys_sequence", map[string]any{"name": "ZSEQ" + stamp, "description": "Z序号",
			"vformat": "{0}", "incrementno": 1, "startno": 1, "cycletype": "N"}, 201)["id"])
		col := scalar(`insert into sys_column(sys_table_id,description,dbname,coltype,nullable,obtainmanner,sequencename,isactive)
  values(10008,'Z序号字段','Z_SEQ_USE','VARCHAR2(20)','Y','sheetNo',$1,'Y') returning id`, "ZSEQ"+stamp)
		defer db.Exec(ctx, "delete from sys_column where id=$1", col)
		defer db.Exec(ctx, "delete from sys_sequence where id=$1", seq)
		code, out := call("DELETE", fmt.Sprintf("/data/sys_sequence/%d", seq), nil)
		if code != 409 || fmt.Sprint(out["error"]) != "当前序号生成器已被有效字段调用，不能删除！" {
			t.Fatal("original BD message", code, out)
		}
		if scalar("select count(*) from sys_sequence where id=$1", seq) != 1 {
			t.Fatal("failed callback must roll back the delete")
		}
		// An inactive field does not block (original isactive='Y' condition).
		if _, err := db.Exec(ctx, "update sys_column set isactive='N' where id=$1", col); err != nil {
			t.Fatal(err)
		}
		must("DELETE", fmt.Sprintf("/data/sys_sequence/%d", seq), nil, 200)
	})

	t.Run("GROUPS_AM", func(t *testing.T) {
		group := scalar("insert into xhsky_group(name,sgrade,isactive) values($1,1,'Y') returning id", "ZG"+stamp)
		low := scalar("insert into xhsky_user(username,password_hash,display_name,isactive,sgrade) values($1,'!','Z低',true,0) returning id", "zlow"+stamp)
		high := scalar("insert into xhsky_user(username,password_hash,display_name,isactive,sgrade) values($1,'!','Z高',true,9) returning id", "zhigh"+stamp)
		null := scalar("insert into xhsky_user(username,password_hash,display_name,isactive,sgrade) values($1,'!','Z空',true,null) returning id", "znull"+stamp)
		defer db.Exec(ctx, "delete from xhsky_user where id = any($1)", []int64{low, high, null})
		defer db.Exec(ctx, "delete from xhsky_group_user where group_id=$1", group)
		defer db.Exec(ctx, "delete from xhsky_group where id=$1", group)
		for _, u := range []int64{low, high, null} {
			if _, err := db.Exec(ctx, "insert into xhsky_group_user(user_id,group_id) values($1,$2)", u, group); err != nil {
				t.Fatal(err)
			}
		}
		must("PATCH", fmt.Sprintf("/data/sys_groups/%d", group), map[string]any{"description": "Z修改"}, 200)
		if scalar("select sgrade from xhsky_user where id=$1", low) != 1 || scalar("select sgrade from xhsky_user where id=$1", high) != 9 {
			t.Fatal("members not raised to group grade only when lower")
		}
		// Oracle: NULL < n is not true, so a NULL user grade is left unchanged.
		if text("select sgrade::text from xhsky_user where id=$1", null) != "<null>" {
			t.Fatal("NULL grade changed")
		}
	})

	t.Run("AD_COLUMNSGRADE_AC", func(t *testing.T) {
		// Live field-policy editors resolve references against published structure.
		// Use an existing field rather than an unpublished virtual-field fixture.
		col := scalar("select id from sys_column where sys_table_id=10008 and dbname='DESCRIPTION'")
		var original *string
		if err := db.QueryRow(ctx, "select props from sys_column where id=$1", col).Scan(&original); err != nil {
			t.Fatal(err)
		}
		defer db.Exec(ctx, "update sys_column set props=$1 where id=$2", original, col)
		if _, err := db.Exec(ctx, `update sys_column set props='{"keep":1}' where id=$1`, col); err != nil {
			t.Fatal(err)
		}
		g := number(must("POST", "/data/sys_columnsgrade", map[string]any{"sys_table_id": 10008, "sys_column_id": col, "sgrade": 5}, 201)["id"])
		defer db.Exec(ctx, "delete from sys_columnsgrade where id=$1", g)
		if got := text("select props::jsonb::text from sys_column where id=$1", col); got != `{"keep": 1}` {
			t.Fatal("local grade changed shared properties", got)
		}
		// Use a global grade for the authenticated administrator's update.
		if _, err := db.Exec(ctx, "update sys_columnsgrade set sys_client_id=null,sys_org_id=null where id=$1", g); err != nil {
			t.Fatal(err)
		}
		must("PATCH", fmt.Sprintf("/data/sys_columnsgrade/%d", g), map[string]any{"sgrade": 7}, 200)
		if text("select props::jsonb->>'sgrade' from sys_column where id=$1", col) != "7" {
			t.Fatal("AM sync")
		}
		// NULL grade removes the key and keeps other properties; an empty object becomes NULL.
		if _, err := db.Exec(ctx, "select xhsky_legacy.ad_columnsgrade_sync($1,null)", col); err != nil {
			t.Fatal(err)
		}
		if text("select props from sys_column where id=$1", col) != `{"keep": 1}` {
			t.Fatal("NULL keeps others", text("select props from sys_column where id=$1", col))
		}
		db.Exec(ctx, `update sys_column set props='{"sgrade":3}' where id=$1`, col)
		db.Exec(ctx, "select xhsky_legacy.ad_columnsgrade_sync($1,null)", col)
		if text("select props from sys_column where id=$1", col) != "<null>" {
			t.Fatal("empty object must become NULL")
		}
		// Invalid JSON keeps the original error and rolls back.
		db.Exec(ctx, `update sys_column set props='not json' where id=$1`, col)
		code, out := call("PATCH", fmt.Sprintf("/data/sys_columnsgrade/%d", g), map[string]any{"sgrade": 2})
		if code != 422 || !strings.HasPrefix(fmt.Sprint(out["error"]), "扩展属性不符合JSON格式:not json") {
			t.Fatal("invalid props", code, out)
		}
		if scalar("select sgrade from sys_columnsgrade where id=$1", g) != 7 {
			t.Fatal("failed callback must roll back the save")
		}
		if _, err := db.Exec(ctx, "select xhsky_legacy.ad_columnsgrade_sync(-1,1)"); err == nil || !strings.Contains(err.Error(), "找不到指定的字段 P_COLUMN_ID=-1") {
			t.Fatal("missing column", err)
		}
	})

	t.Run("AD_TABLE_AC_AM", func(t *testing.T) {
		sub := number(must("POST", "/data/sys_subsystem", map[string]any{"name": "Z子系统" + stamp, "orderno": 901}, 201)["id"])
		cat := number(must("POST", "/data/sys_tablecategory", map[string]any{"name": "Z类别" + stamp, "sys_subsystem_id": sub}, 201)["id"])
		name := "Z_TBL_" + stamp
		table := number(must("POST", "/data/sys_table", map[string]any{"name": strings.ToLower(name), "description": "Z表", "sys_tablecategory_id": cat}, 201)["id"])
		item := number(must("POST", "/data/sys_table", map[string]any{"name": strings.ToLower(name) + "item", "description": "Z明细",
			"sys_tablecategory_id": cat, "parent_table_id": table}, 201)["id"])
		defer func() {
			for _, id := range []int64{item, table} {
				db.Exec(ctx, `update sys_table set pk_column_id=null,ak_column_id=null,dk_column_id=null,sys_directory_id=null,
  parent_column_id=null,summary_column_id=null,istree=null where id=$1`, id)
				db.Exec(ctx, "delete from sys_column where sys_table_id=$1", id)
				db.Exec(ctx, "delete from b_groupperm where sys_directory_id in(select id from sys_directory where sys_table_id=$1)", id)
				db.Exec(ctx, "delete from sys_directory where sys_table_id=$1", id)
				db.Exec(ctx, "delete from sys_table where id=$1", id)
			}
			db.Exec(ctx, "delete from sys_tablecategory where id=$1", cat)
			db.Exec(ctx, "delete from sys_subsystem where id=$1", sub)
		}()
		// Exactly once: nine system fields, ID becomes PK/AK/DK, ORDERNO defaulted, one directory.
		if n := scalar("select count(*) from sys_column where sys_table_id=$1", table); n != 9 {
			t.Fatal("system fields", n)
		}
		var keys []string
		rows, _ := db.Query(ctx, "select dbname from sys_column where sys_table_id=$1 order by orderno", table)
		for rows.Next() {
			var k string
			rows.Scan(&k)
			keys = append(keys, k)
		}
		rows.Close()
		want := "ID,(" + name + ".ID+100),OWNERID,MODIFIERID,CREATIONDATE,MODIFIEDDATE,SYS_CLIENT_ID,SYS_ORG_ID,ISACTIVE"
		if strings.Join(keys, ",") != want {
			t.Fatal("system field order", keys)
		}
		if scalar(`select count(*) from sys_table t join sys_column c on c.id=t.pk_column_id and c.id=t.ak_column_id
  and c.id=t.dk_column_id where t.id=$1 and c.dbname='ID'`, table) != 1 {
			t.Fatal("PK/AK/DK")
		}
		if scalar("select count(*) from sys_table where id=$1 and orderno is not null", table) != 1 {
			t.Fatal("orderno default")
		}
		if text("select d.name from sys_directory d join sys_table t on t.sys_directory_id=d.id where t.id=$1", table) != name+"_LIST" {
			t.Fatal("sys_directory")
		}
		if scalar("select count(*) from sys_directory where sys_table_id=$1", item) != 0 {
			t.Fatal("ITEM/child tables get no directory")
		}
		for _, id := range []int64{table, item} {
			if scalar(`select count(*) from sys_column c cross join sys_table org
where c.sys_table_id=$1 and org.name='SYS_ORG' and c.coltype='number(10)' and c.nullable='Y'
  and c.isactive='Y' and c.mask='0000000000' and c.modifiable='N' and c.defaultvalue is null
  and ((c.dbname='SYS_CLIENT_ID' and c.obtainmanner='byPage' and c.ref_column_id is null)
    or (c.dbname='SYS_ORG_ID' and c.obtainmanner='object' and c.ref_column_id=org.pk_column_id))`, id) != 2 {
				t.Fatal("missing standard tenant/organization fields", id)
			}
		}
		// No DDL: the physical table is not created by the callback.
		if scalar("select count(*) from information_schema.tables where table_name=lower($1)", name) != 0 {
			t.Fatal("callback must not run DDL")
		}
		// Mask check: original letters plus V.
		code, out := call("POST", "/data/sys_table", map[string]any{"name": name + "_BAD", "description": "Z坏", "sys_tablecategory_id": cat, "mask": "AMX"})
		// The new metadata validation rejects it before the callback runs.
		if code != 422 || out["error"] != "表MASK无效" {
			t.Fatal("mask", code, out)
		}
		// The ported check itself keeps the original message.
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, "update sys_table set mask='AMX' where id=$1", table); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, "select xhsky_legacy.ad_table_ac($1)", table)
		tx.Rollback(ctx)
		if err == nil || !strings.Contains(err.Error(), `Table mask must be in "AMDQPSGU", input is:AMX`) {
			t.Fatal("ported mask check", err)
		}
		if scalar("select count(*) from sys_table where name=$1", name+"_BAD") != 0 {
			t.Fatal("rejected create persisted")
		}
		// AM: directory description follows the table; tree rules.
		must("PATCH", fmt.Sprintf("/data/sys_table/%d", table), map[string]any{"description": "Z表改"}, 200)
		if text("select description from sys_directory where sys_table_id=$1", table) != "Z表改" {
			t.Fatal("directory description sync")
		}
		code, out = call("PATCH", fmt.Sprintf("/data/sys_table/%d", table), map[string]any{"istree": "Y"})
		if code != 422 || out["error"] != "必须设置汇总标识字段和父节点字段" {
			t.Fatal("tree needs columns", code, out)
		}
		if text("select coalesce(istree,'N') from sys_table where id=$1", table) == "Y" {
			t.Fatal("failed AM must roll back")
		}
		owner := scalar("select id from sys_column where sys_table_id=$1 and dbname='OWNERID'", table)
		active := scalar("select id from sys_column where sys_table_id=$1 and dbname='ISACTIVE'", table)
		code, out = call("PATCH", fmt.Sprintf("/data/sys_table/%d", table), map[string]any{"istree": "Y", "parent_column_id": owner, "summary_column_id": active})
		if code != 422 || out["error"] != "父节点字段应该以本表的PK为FK" {
			t.Fatal("parent must reference own PK", code, out)
		}
		pk := scalar("select pk_column_id from sys_table where id=$1", table)
		db.Exec(ctx, "update sys_column set ref_column_id=$1 where id=$2", pk, owner)
		desc := scalar("select id from sys_column where sys_table_id=$1 and dbname='MODIFIEDDATE'", table)
		code, out = call("PATCH", fmt.Sprintf("/data/sys_table/%d", table), map[string]any{"istree": "Y", "parent_column_id": owner, "summary_column_id": desc})
		if code != 422 || out["error"] != "汇总标识字段字段应该是选项型(YESNO)" {
			t.Fatal("summary must be YESNO", code, out)
		}
		must("PATCH", fmt.Sprintf("/data/sys_table/%d", table), map[string]any{"istree": "Y", "parent_column_id": owner, "summary_column_id": active}, 200)
	})

	t.Run("AD_COLUMN_AC_AM_BD", func(t *testing.T) {
		name := "z_colt_" + stamp
		table := number(must("POST", "/data/sys_table", map[string]any{"name": name, "description": "Z字段表", "sys_tablecategory_id": 100}, 201)["id"])
		defer func() {
			call("DELETE", fmt.Sprintf("/data/sys_table/%d", table), nil)
			db.Exec(ctx, "delete from sys_column where sys_table_id=$1", table)
			db.Exec(ctx, "delete from b_groupperm where sys_directory_id in(select id from sys_directory where sys_table_id=$1)", table)
			db.Exec(ctx, "delete from sys_directory where sys_table_id=$1", table)
			db.Exec(ctx, "delete from sys_table where id=$1", table)
		}()
		base := func(extra map[string]any) map[string]any {
			v := map[string]any{"sys_table_id": table, "dbname": "Z_F", "description": "Z字段", "coltype": "VARCHAR2(40)",
				"mask": "1111111111", "show_comments": "N"}
			for k, x := range extra {
				v[k] = x
			}
			return v
		}
		for _, c := range []struct {
			extra map[string]any
			want  string
		}{
			{map[string]any{"coltype": "DATE", "dbname": "Z_D"}, "请使用NUMBER(8)代替 DATE字段类型:Z_D"},
			{map[string]any{"dbname": "MODULE"}, "保留字段名称，禁止使用:MODULE"},
			{map[string]any{"description": "甲,乙"}, "字段描述中不能包含逗号"},
			{map[string]any{"coltype": "FOO(1)"}, "@invalid-column-type@:FOO(1)"},
			{map[string]any{"coltype": "VARCHAR2(4a)"}, "@invalid-column-type@:VARCHAR2(4a)"},
			// The new metadata validation rejects a bad mask before the callback runs.
			{map[string]any{"mask": "1112111111"}, "字段MASK须为十位0/1"},
			{map[string]any{"obtainmanner": "select"}, "必须设置对应的下拉选项组！"},
			{map[string]any{"sequencename": "X", "sys_limitvalue_group_id": 238}, "不允许同时设置编号生成器或下拉选项组或外键(FK)！"},
		} {
			code, out := call("POST", "/data/sys_column", base(c.extra))
			if code != 422 || fmt.Sprint(out["error"]) != c.want {
				t.Fatalf("%v: want %q got %d %v", c.extra, c.want, code, out)
			}
		}
		if _, err := db.Exec(ctx, "select xhsky_legacy.ad_column_check_type('X','VARCHAR2(10)')"); err != nil {
			t.Fatal(err)
		}
		// Normalisation: NAME = TABLE.DBNAME, modifiable follows mask bit 4, ORDERNO default, AK/DK move.
		col := number(must("POST", "/data/sys_column", base(map[string]any{"dbname": "Z_OK", "mask": "1110111111", "isak": "Y", "isdk": "Y"}), 201)["id"])
		if text("select name||'|'||dbname||'|'||modifiable from sys_column where id=$1", col) != strings.ToUpper(name)+".Z_OK|Z_OK|N" {
			t.Fatal("normalised", text("select name||'|'||dbname||'|'||modifiable from sys_column where id=$1", col))
		}
		if scalar("select count(*) from sys_table where id=$1 and ak_column_id=$2 and dk_column_id=$2", table, col) != 1 {
			t.Fatal("AK/DK moved to the new field")
		}
		if scalar("select count(*) from sys_column where sys_table_id=$1 and (isak='Y' or isdk='Y') and id<>$2", table, col) != 0 {
			t.Fatal("other AK/DK cleared")
		}
		if scalar("select coalesce(orderno,0) from sys_column where id=$1", col) == 0 {
			t.Fatal("orderno default")
		}
		// AM also validates ON DELETE for references.
		code, out := call("PATCH", fmt.Sprintf("/data/sys_column/%d", col), map[string]any{"ref_column_id": 1303, "coltype": "NUMBER(10)",
			"obtainmanner": "object", "isak": "N", "isdk": "N"})
		if code != 422 || out["error"] != "该字段为外键字段请设置对应的外键动作" {
			t.Fatal("ondelete", code, out)
		}
		// BD: PK/AK fields cannot be deleted; reference targets cannot be deleted.
		pk := scalar("select pk_column_id from sys_table where id=$1", table)
		code, out = call("DELETE", fmt.Sprintf("/data/sys_column/%d", pk), nil)
		if code != 409 || out["error"] != "该字段的是表的PK/AK，请重新定义PK/AK再删除！" {
			t.Fatal("pk delete", code, out)
		}
		ref := scalar(`insert into sys_column(sys_table_id,description,dbname,coltype,nullable,ref_column_id,ondelete,isactive)
  values($1,'Z引用','Z_REF','NUMBER(10)','Y',$2,'NOACTION','Y') returning id`, table, col)
		code, out = call("DELETE", fmt.Sprintf("/data/sys_column/%d", col), nil)
		if code != 409 || out["error"] != "存在对该字段的外键引用，不能删除！" {
			t.Fatal("referenced delete", code, out)
		}
		db.Exec(ctx, "delete from sys_column where id=$1", ref)
		db.Exec(ctx, "update sys_table set ak_column_id=pk_column_id,dk_column_id=pk_column_id where id=$1", table)
		must("DELETE", fmt.Sprintf("/data/sys_column/%d", col), nil, 200)
	})

	t.Run("AD_TABLE_BD", func(t *testing.T) {
		name := "z_del_" + stamp
		table := number(must("POST", "/data/sys_table", map[string]any{"name": name, "description": "Z删表", "sys_tablecategory_id": 100}, 201)["id"])
		other := number(must("POST", "/data/sys_table", map[string]any{"name": name + "_o", "description": "Z引用表", "sys_tablecategory_id": 100}, 201)["id"])
		defer func() {
			for _, id := range []int64{other, table} {
				db.Exec(ctx, "update sys_table set pk_column_id=null,ak_column_id=null,dk_column_id=null,sys_directory_id=null where id=$1", id)
				db.Exec(ctx, "delete from sys_column where sys_table_id=$1", id)
				db.Exec(ctx, "delete from b_groupperm where sys_directory_id in(select id from sys_directory where sys_table_id=$1)", id)
				db.Exec(ctx, "delete from sys_directory where sys_table_id=$1", id)
				db.Exec(ctx, "delete from sys_table where id=$1", id)
			}
		}()
		pk := scalar("select pk_column_id from sys_table where id=$1", table)
		ref := scalar(`insert into sys_column(sys_table_id,description,dbname,coltype,nullable,ref_column_id,ondelete,isactive)
  values($1,'Z外键','Z_FK','NUMBER(10)','Y',$2,'NOACTION','Y') returning id`, other, pk)
		code, out := call("DELETE", fmt.Sprintf("/data/sys_table/%d", table), nil)
		if code != 409 || out["error"] != "存在对该表字段的外键引用，不能删除！" {
			t.Fatal("referenced table", code, out)
		}
		if scalar("select count(*) from sys_column where sys_table_id=$1", table) != 9 {
			t.Fatal("rejected delete must roll back")
		}
		db.Exec(ctx, "delete from sys_column where id=$1", ref)
		dir := scalar("select sys_directory_id from sys_table where id=$1", table)
		must("DELETE", fmt.Sprintf("/data/sys_table/%d", table), nil, 200)
		if scalar("select count(*) from sys_column where sys_table_id=$1", table) != 0 ||
			scalar("select count(*) from sys_directory where id=$1", dir) != 0 ||
			scalar("select count(*) from b_groupperm where sys_directory_id=$1", dir) != 0 {
			t.Fatal("fields, own directory and its permissions removed")
		}
	})

	t.Run("SYS_USERS", func(t *testing.T) {
		uname := "Z_User_" + stamp
		code, out := call("POST", "/data/sys_users", map[string]any{"name": "z@" + stamp, "truename": "Z", "email": "z" + stamp + "@example.test"})
		if code != 422 || out["error"] != "用户名中含非法字符，请勿使用字母或数字以外的字符!" {
			t.Fatal("@ in name", code, out)
		}
		code, out = call("POST", "/data/sys_users", map[string]any{"name": uname, "truename": "Z", "email": "not-mail"})
		if code != 422 || out["error"] != "用户邮箱格式不正确，请重新输入！" {
			t.Fatal("email", code, out)
		}
		if scalar("select count(*) from xhsky_user where lower(username)=lower($1)", uname) != 0 {
			t.Fatal("rejected create rolled back")
		}
		id := number(must("POST", "/data/sys_users", map[string]any{"name": uname, "truename": "Z用户", "email": "Z" + stamp + "@Example.TEST"}, 201)["id"])
		defer func() {
			db.Exec(ctx, "delete from ad_user_pref where sys_user_id=$1", id)
			db.Exec(ctx, "delete from xhsky_group_user where user_id=$1", id)
			db.Exec(ctx, "delete from xhsky_user where id=$1", id)
		}()
		// TRI_USERS_BI lower-cases; USERS_AC: ISSMS off without mobile, ISTREE preference.
		if text("select username||'|'||email||'|'||issms from xhsky_user where id=$1", id) != strings.ToLower(uname)+"|z"+stamp+"@example.test|N" {
			t.Fatal("insert normalisation", text("select username||'|'||email||'|'||issms from xhsky_user where id=$1", id))
		}
		if scalar("select count(*) from ad_user_pref where sys_user_id=$1 and module='sys_option' and name='ISTREE' and value='N'", id) != 1 {
			t.Fatal("ISTREE preference")
		}
		// USERS_AM: Webpos flag must be ten 0/1 characters (checked on the stored row).
		if _, err := db.Exec(ctx, "update xhsky_user set webpos_per='0101' where id=$1", id); err != nil {
			t.Fatal(err)
		}
		code, out = call("PATCH", fmt.Sprintf("/data/sys_users/%d", id), map[string]any{"truename": "Z"})
		if code != 422 || out["error"] != "Webpos权限标识长度必须为10位0或1组成的字段串" {
			t.Fatal("webpos", code, out)
		}
		db.Exec(ctx, "update xhsky_user set webpos_per=null where id=$1", id)
		must("PATCH", fmt.Sprintf("/data/sys_users/%d", id), map[string]any{"truename": "Z改"}, 200)
		// TUUSERS: the shared accounts keep their password.
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		tx.Exec(ctx, "update xhsky_user set email='guest@next99.cn' where id=$1", id)
		_, err = tx.Exec(ctx, "update xhsky_user set password_hash='changed' where id=$1", id)
		tx.Rollback(ctx)
		if err == nil || !strings.Contains(err.Error(), "该账号禁止修改密码") {
			t.Fatal("TUUSERS", err)
		}
		// USERS_BD: root cannot be deleted; memberships go with the user.
		if _, err = db.Exec(ctx, "select xhsky_legacy.users_bd($1)", id); err != nil {
			t.Fatal(err)
		}
		tx, _ = db.Begin(ctx)
		tx.Exec(ctx, "update xhsky_user set username='root' where id=$1", id)
		_, err = tx.Exec(ctx, "select xhsky_legacy.users_bd($1)", id)
		tx.Rollback(ctx)
		if err == nil || !strings.Contains(err.Error(), "禁止删除root") {
			t.Fatal("root", err)
		}
	})
}
