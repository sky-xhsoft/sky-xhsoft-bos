package app

import (
	"context"
	"strings"
	"testing"
)

func TestPasswordObtainSave(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var obtain, mask, modifiable, nullable *string
	const where = " where sys_table_id=10005 and dbname='COMMENTS'"
	if err := c.db.QueryRow(ctx, "select obtainmanner,mask,modifiable,nullable from sys_column"+where).
		Scan(&obtain, &mask, &modifiable, &nullable); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := c.db.Exec(ctx, "update sys_column set obtainmanner=$1,mask=$2,modifiable=$3,nullable=$4"+where,
			obtain, mask, modifiable, nullable); err != nil {
			t.Error(err)
		}
	})
	set := func(sql string) {
		t.Helper()
		if _, err := c.db.Exec(ctx, "update sys_column set "+sql+where); err != nil {
			t.Fatal(err)
		}
	}
	set("obtainmanner='password',mask='1111111111',modifiable='Y',nullable='Y'")
	var m Model
	c.json("GET", "/meta/sys_limitvalue_group", nil, 200, &m)
	if f := m.field("comments"); f == nil || !bit(f.Mask, 1) || !bit(f.Mask, 3) {
		t.Fatalf("password capabilities: %+v", f)
	}
	id := c.create("sys_limitvalue_group", map[string]any{"name": "CX2密码字段", "comments": "Mixed-case密文?"})
	check := func(want *string) {
		t.Helper()
		var got *string
		if err := c.db.QueryRow(ctx, "select comments from sys_limitvalue_group where id=$1", id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if (got == nil) != (want == nil) || (got != nil && *got != *want) {
			t.Fatalf("stored: %v want %v", got, want)
		}
	}
	first := "Mixed-case密文?"
	check(&first)
	c.json("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"name": "CX2未传保留"}, 200, nil)
	check(&first)
	second := "changed中文"
	c.json("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": second}, 200, nil)
	check(&second)
	var row map[string]any
	c.json("GET", "/data/sys_limitvalue_group/"+id, nil, 200, &row)
	if row["comments"] != second {
		t.Fatalf("ordinary field read: %v", row["comments"])
	}
	for _, v := range []any{"", nil} {
		c.json("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": v}, 200, nil)
		check(nil)
	}
	set("nullable='N'")
	for _, v := range []any{"", nil} {
		w := c.send("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": v})
		if w.Code != 422 || !strings.Contains(w.Body.String(), "为必填项") {
			t.Fatalf("required: %d %s", w.Code, w.Body)
		}
	}
	set("nullable='Y',modifiable='N'")
	c.json("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": "denied"}, 422, nil)
	set("modifiable='Y',mask='1010111111'")
	c.json("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": "denied"}, 422, nil)
	c.json("POST", "/data/sys_limitvalue_group", map[string]any{"name": "denied", "comments": "denied"}, 422, nil)
	// Account credentials remain absent from the public model and unwritable.
	c.json("GET", "/meta/sys_users", nil, 200, &m)
	for _, key := range []string{"password", "passwordhash", "password_hash"} {
		if m.field(key) != nil {
			t.Fatalf("credential visible: %s", key)
		}
		c.json("PATCH", "/data/sys_users/1", map[string]any{key: "denied"}, 403, nil)
	}
}

func TestPasswordLogicalSave(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	for _, tableID := range []int{971000, 971200} {
		var obtain, mod *string
		if err := c.db.QueryRow(ctx, "select obtainmanner,modifiable from sys_column where sys_table_id=$1 and dbname='NAME'", tableID).
			Scan(&obtain, &mod); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := c.db.Exec(ctx, "update sys_column set obtainmanner=$1,modifiable=$2 where sys_table_id=$3 and dbname='NAME'", obtain, mod,
				tableID); err != nil {
				t.Error(err)
			}
		})
		if _, err := c.db.Exec(ctx, "update sys_column set obtainmanner='password' where sys_table_id=$1 and dbname='NAME'", tableID); err != nil {
			t.Fatal(err)
		}
	}
	id := c.create("q4_test_tree_east", map[string]any{"name": "CX2逻辑密码"})
	c.json("PATCH", "/data/q4_test_tree_east/"+id, map[string]any{"name": "CX2修改密码"}, 200, nil)
	var name string
	if err := c.db.QueryRow(ctx, "select name from q4_test_tree_node where id=$1", id).Scan(&name); err != nil || name != "CX2修改密码" {
		t.Fatalf("stored: %s %v", name, err)
	}
	if _, err := c.db.Exec(ctx, "update sys_column set modifiable='N' where sys_table_id=971000 and dbname='NAME'"); err != nil {
		t.Fatal(err)
	}
	c.json("PATCH", "/data/q4_test_tree_east/"+id, map[string]any{"name": "denied"}, 422, nil)
}

func TestPasswordObtainPreservesCase(t *testing.T) {
	f := Field{Label: "口令", Type: "text", Obtain: "password", Uppercase: true}
	got, err := validateType(f, "AbC密码")
	if err != nil || got != "AbC密码" {
		t.Fatalf("password changed: %v %v", got, err)
	}
	f.Obtain = "byPage"
	got, err = validateType(f, "AbC密码")
	if err != nil || got != "ABC密码" {
		t.Fatalf("ordinary uppercase regressed: %v %v", got, err)
	}
}
