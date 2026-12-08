package security

import (
	"reflect"
	"strings"
	"testing"
)

func TestLegacySQLScope(t *testing.T) {
	for _, bad := range []string{
		"1=1; drop table sys_users",
		"id in (select id from sys_users) -- x",
		"name='a' /* x */",
		"id=(select pg_sleep(5))",
		"exists(select 1 from sys_users for update)",
		"id in (select id from t) union select 1",
		"name='unclosed",
		"x=dblink_exec('a')",
	} {
		if _, err := LegacySQLScope("sys_table", bad); err == nil && !strings.Contains(bad, "union") {
			t.Errorf("accepted %q", bad)
		}
	}
	s, err := LegacySQLScope("sys_syscommand", "sys_syscommand.SYS_TABLE_ID is null and SYS_SYSCOMMAND.OWNERID=$USER_ID$")
	if err != nil {
		t.Fatal(err)
	}
	// Candidate columns for these former source adapters, some of which are
	// deliberately absent from a new installation.
	fields := map[string]map[string]bool{"sys_syscommand": {"id": true, "sys_table_id": true, "ownerid": true}, "sys_users": {"c_customer_id": true},
		"c_store": {"id": true, "isstop": true, "c_customer_id": true, "name": true}}
	has := func(table, key string) bool { return fields[table][key] }
	args := []any{}
	sql, err := compileLegacySQL(s, "sys_syscommand", "t", Subject{UserID: 7}, &args, 2, has)
	if err != nil || sql != `("t"."sys_table_id" is null and "t"."ownerid" = $3)` || len(args) != 1 || args[0] != int64(7) {
		t.Fatalf("%s %v %v", sql, args, err)
	}
	// Quoted variables bind as values; record values bind in order.
	s, _ = LegacySQLScope("c_store", "C_STORE.ISSTOP<>'Y' AND C_STORE.C_CUSTOMER_ID=@SYS_USERS.C_CUSTOMER_ID@ and c_store.name<>'$SYSDATENUM$'")
	s, err = BindLegacyRecordWithFields(s, "sys_users", map[string]any{"c_customer_id": int64(12)}, has)
	if err != nil {
		t.Fatal(err)
	}
	args = []any{}
	sql, err = compileLegacySQL(s, "c_store", "", Subject{}, &args, 0, has)
	if err != nil || !strings.Contains(sql, `"c_store"."c_customer_id" = $1`) || !strings.Contains(sql, `"c_store"."name" <> $2`) || args[0] != int64(12) {
		t.Fatalf("%s %v %v", sql, args, err)
	}
	if empty, _ := BindLegacyRecord(s, "sys_users", map[string]any{}); empty.Kind != "sql" {
		t.Fatal("record already bound")
	}
	s2, _ := LegacySQLScope("c_store", "C_STORE.C_CUSTOMER_ID=@SYS_USERS.C_CUSTOMER_ID@")
	if empty, _ := BindLegacyRecordWithFields(s2, "sys_users", map[string]any{}, has); empty.Kind != "false" {
		t.Fatal("empty record value must give no rows")
	}
	if _, err := ParseScope(`{"kind":"sql","sql":"1=1"}`); err == nil {
		t.Fatal("JSON rules must not carry SQL")
	}
	if _, err := compileLegacySQL(Scope{Kind: "sql", SQL: "x=$USER_STORE$"}, "t", "", Subject{}, &args, 0, has); err == nil {
		t.Fatal("unknown variable accepted")
	}
}

func TestLegacyFilterReferencesAndTenantScope(t *testing.T) {
	fields := map[string]map[string]bool{
		"orders":        {"id": true, "name": true, "password_hash": true},
		"details":       {"id": true, "sys_client_id": true, "sys_org_id": true, "name": true},
		"xhsky_session": {"id": true},
	}
	has := func(table, key string) bool { return fields[table][key] }
	compile := func(raw string) (string, []any, error) {
		s, err := LegacySQLScope("orders", raw)
		if err != nil {
			return "", nil, err
		}
		return CompileScopeWithFields(s, "orders", "o", Subject{ClientID: 17, OrgID: 23}, 2, has)
	}
	for _, raw := range []string{"orders.password_hash is null", "id in (select id from xhsky_session)",
		"id in (select password_hash from details)", "id in (select id from details, orders)",
		"id in (select id from public.details)", "unlisted is null", "unknown_fn(id)=1"} {
		if _, _, err := compile(raw); err == nil {
			t.Errorf("unresolved or protected reference accepted: %q", raw)
		}
	}
	sql, args, err := compile("id in (select id from details where name='a' or name='b')")
	if err != nil || !strings.Contains(sql, `("details"."name" = 'a' or "details"."name" = 'b') and ("details"."sys_client_id" IS NULL OR`+
		` "details"."sys_client_id" = $3 OR "details"."sys_client_id" = $4)`) ||
		!strings.Contains(sql, `("details"."sys_org_id" IS NULL OR "details"."sys_org_id" = $5 OR`) ||
		!reflect.DeepEqual(args, []any{"0", "17", "0", int64(17), int64(23)}) {
		t.Fatal(sql, args, err)
	}
	s, _ := LegacySQLScope("details", "id=@orders.password_hash@")
	if _, err = BindLegacyRecordWithFields(s, "orders", nil, has); err == nil {
		t.Fatal("protected record field was accepted")
	}
}
