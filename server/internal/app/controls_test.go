package app

import (
	"context"
	"encoding/json"
	"net/url"
	"reflect"
	"testing"
)

func TestOptionINFilter(t *testing.T) {
	m := &Model{Fields: []Field{{Key: "state", Type: "text", OptionGroup: 1, Expr: `"state"`}}, Args: []any{"scope"}}
	for _, tc := range []struct {
		value   any
		clause  string
		args    []any
		invalid bool
	}{
		{[]string{"Y", "N"}, `"state" IN ($2,$3)`, []any{"scope", "Y", "N"}, false},
		{[]string{}, "true", []any{"scope"}, false},
		{[]string{"Y'); DROP TABLE x;--"}, `"state" IN ($2)`, []any{"scope", "Y'); DROP TABLE x;--"}, false},
		{[]any{map[string]any{"value": "Y"}}, "", nil, true},
	} {
		raw, _ := json.Marshal(map[string]any{"state": tc.value})
		clause, args, err := compileFilter(m, url.Values{"filter": {string(raw)}})
		if tc.invalid {
			if err == nil {
				t.Fatal("invalid type accepted")
			}
			continue
		}
		if err != nil || clause != tc.clause || !reflect.DeepEqual(args, tc.args) {
			t.Fatal(clause, args, err)
		}
	}
	m.Fields[0].OptionGroup = 0
	if _, _, err := compileFilter(m, url.Values{"filter": {`{"state":["Y"]}`}}); err == nil {
		t.Fatal("non-option array accepted")
	}
}

func TestCheckboxGroupNormalization(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Existing published field/group; the transaction leaves no metadata changes.
	var group int64
	if err = tx.QueryRow(ctx, `select sys_limitvalue_group_id::bigint from sys_limitvalue where isactive='Y'
 group by sys_limitvalue_group_id having count(*)>=2 order by sys_limitvalue_group_id limit 1`).Scan(&group); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, "select value from sys_limitvalue where sys_limitvalue_group_id=$1 and isactive='Y' order by orderno nulls last,id", group)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, key)
	}
	rows.Close()
	if len(keys) < 2 {
		t.Fatal("fixture requires two options")
	}
	f := Field{Label: "多值选项", OptionGroup: group, DisplayType: "checkbox-group"}
	value, err := normalizeOptions(ctx, tx, f, keys[1]+","+keys[0]+","+keys[1])
	if err != nil || value != keys[0]+","+keys[1] {
		t.Fatal(value, err)
	}
	if _, err = normalizeOptions(ctx, tx, f, "__missing__"); err == nil {
		t.Fatal("unknown choice accepted")
	}
	if _, err = tx.Exec(ctx, "update sys_limitvalue set isactive='N' where sys_limitvalue_group_id=$1 and value=$2", group, keys[1]); err != nil {
		t.Fatal(err)
	}
	publishTestMetadata(t, tx)
	if _, err = normalizeOptions(ctx, tx, f, keys[1]); err == nil {
		t.Fatal("inactive choice accepted")
	}
}

func TestCheckboxGroupStorage(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var column, group int64
	var oldGroup *int64
	var display *string
	err := c.db.QueryRow(ctx, `select c.id,c.sys_limitvalue_group_id::bigint,c.displaytype from sys_column c
 join sys_table t on t.id=c.sys_table_id where t.name='SYS_SUBSYSTEM' and c.dbname='NAME'`).Scan(&column, &oldGroup, &display)
	if err != nil {
		t.Fatal(err)
	}
	err = c.db.QueryRow(ctx, `select sys_limitvalue_group_id::bigint from sys_limitvalue where isactive='Y'
 group by sys_limitvalue_group_id having count(*)>=2 order by sys_limitvalue_group_id limit 1`).Scan(&group)
	if err != nil {
		t.Fatal(err)
	}
	// A synthetic option group is unnecessary: exercise published choices on a temporary metadata binding.
	if _, err = c.db.Exec(ctx, "update sys_column set sys_limitvalue_group_id=$1,displaytype='checkbox-group' where id=$2", group, column); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_column set sys_limitvalue_group_id=$1,displaytype=$2 where id=$3", oldGroup, display, column)
	})
	rows, err := c.db.Query(ctx, `select value from sys_limitvalue where sys_limitvalue_group_id=$1 and isactive='Y'
 order by orderno nulls last,id limit 2`, group)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, key)
	}
	rows.Close()
	var created map[string]any
	c.json("POST", "/data/sys_subsystem", map[string]any{
		"name": keys[1] + "," + keys[0],
	}, 201, &created)
	id := str(created["id"])
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from sys_subsystem where id=$1", id) })
	var row map[string]any
	c.json("GET", "/data/sys_subsystem/"+id, nil, 200, &row)
	if row["name"] != keys[0]+","+keys[1] {
		t.Fatal(row)
	}
	c.json("PATCH", "/data/sys_subsystem/"+id, map[string]any{"name": keys[1]}, 200, nil)
	c.json("GET", "/data/sys_subsystem/"+id, nil, 200, &row)
	if row["name"] != keys[1] {
		t.Fatal(row)
	}
	c.json("PATCH", "/data/sys_subsystem/"+id, map[string]any{"name": "__missing__"}, 422, nil)
}
