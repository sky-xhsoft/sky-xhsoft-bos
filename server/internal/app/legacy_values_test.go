package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetadataCommentLengths(t *testing.T) {
	c := newAPITest(t)
	var lengthError string
	for table, id := range map[string]int64{"sys_table": 1470, "sys_column": 1471} {
		var model Model
		c.json("GET", "/meta/"+table, nil, 200, &model)
		f := model.field("comments")
		if f == nil || f.ID != id || f.MaxLength != 1000 {
			t.Fatalf("%s comments: %+v", table, f)
		}
		if table == "sys_table" {
			lengthError = f.Label + "超出最大长度"
		}
		// Both BMP and supplementary characters count once, regardless of UTF-8 bytes.
		if _, err := validateType(*f, strings.Repeat("中😀", 500)); err != nil {
			t.Fatal(err)
		}
		if _, err := validateType(*f, strings.Repeat("中😀", 500)+"字"); err == nil {
			t.Fatal("1001 characters accepted")
		}
	}
	path := "/data/sys_table/10085"
	var old map[string]any
	c.json("GET", path, nil, 200, &old)
	if len([]rune(str(old["comments"]))) <= 120 {
		t.Fatal("missing historical USERS comments")
	}
	t.Cleanup(func() { c.json("PATCH", path, map[string]any{"orderno": old["orderno"]}, 200, nil) })
	c.json("PATCH", path, map[string]any{"orderno": number(old["orderno"]) + 1}, 200, nil)
	var saved map[string]any
	c.json("GET", path, nil, 200, &saved)
	if saved["comments"] != old["comments"] || number(saved["orderno"]) != number(old["orderno"])+1 {
		t.Fatal("unsubmitted comments or changed order not preserved")
	}
	c.json("PATCH", path, map[string]any{"comments": strings.Repeat("字", 1001)}, 422, nil)
	var rejected map[string]string
	c.json("POST", "/data/sys_table", map[string]any{
		"name": "cx4_invalid", "sys_tablecategory_id": 100, "mask": "Q", "description": "超长拒绝", "comments": strings.Repeat("字", 1001),
	}, 422, &rejected)
	if rejected["error"] != lengthError {
		t.Fatal(rejected)
	}
}

func TestPatchRetainsLegacyValues(t *testing.T) {
	c := newAPITest(t)
	var user identity
	c.json("GET", "/me", nil, 200, &user)
	id := c.create("sys_limitvalue_group", map[string]any{"name": "CX4旧值" + c.csrf[:6]})
	for _, tc := range []struct {
		name, old, bad, message string
		configure               func(*Field)
	}{
		{"length", "历史超长内容", "新的超长内容", "超出最大长度", func(f *Field) { f.MaxLength = 2 }},
		{"number", "旧数字", "新数字", "必须是数字", func(f *Field) { f.Type = "number" }},
		{"regex", "old", "bad", "格式无效", func(f *Field) { f.Regex = "^[A-Z]+$" }},
		{"json", "{old", "{bad", "不是有效的 JSON", func(f *Field) { f.DisplayType = "json" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), userKey, user)
			tx, err := c.db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			ctx = context.WithValue(ctx, transactionKey{}, tx)
			if _, err = tx.Exec(ctx, "update sys_limitvalue_group set comments=$1 where id=$2", tc.old, id); err != nil {
				t.Fatal(err)
			}
			m, err := c.app.model(ctx, "sys_limitvalue_group")
			if err != nil {
				t.Fatal(err)
			}
			tc.configure(m.field("comments"))
			r := httptest.NewRequest("PATCH", "/api/data/sys_limitvalue_group/"+id, nil).WithContext(ctx)
			if _, err = c.app.saveWithinTx(r, tx, m, number(id), map[string]any{"name": "CX4_CHANGED" + c.csrf[:6]}, nil, 0, mutationOptions{}); err != nil {
				t.Fatal("unsubmitted legacy value blocked save:", err)
			}
			var retained string
			if err = tx.QueryRow(ctx, "select comments from sys_limitvalue_group where id=$1", id).Scan(&retained); err != nil || retained != tc.old {
				t.Fatalf("legacy value changed: %q %v", retained, err)
			}
			for _, recordID := range []int64{number(id), 0} {
				_, err = c.app.saveWithinTx(r, tx, m, recordID, map[string]any{"name": "CX4_BAD", "comments": tc.bad}, nil, 0, mutationOptions{})
				if err == nil || !strings.Contains(err.Error(), tc.message) {
					t.Fatalf("id=%d invalid value: %v", recordID, err)
				}
			}
		})
	}
}

func TestPatchRetainedRequired(t *testing.T) {
	c := newAPITest(t)
	var user identity
	c.json("GET", "/me", nil, 200, &user)
	id := c.create("sys_limitvalue_group", map[string]any{"name": "CX4必填" + c.csrf[:6]})
	ctx := context.WithValue(context.Background(), userKey, user)
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	ctx = context.WithValue(ctx, transactionKey{}, tx)
	m, err := c.app.model(ctx, "sys_limitvalue_group")
	if err != nil {
		t.Fatal(err)
	}
	f := m.field("comments")
	f.Required = true
	r := httptest.NewRequest("PATCH", fmt.Sprintf("/api/data/sys_limitvalue_group/%s", id), nil).WithContext(ctx)
	check := func(wantError bool, values map[string]any) {
		t.Helper()
		_, err := c.app.saveWithinTx(r, tx, m, number(id), values, nil, 0, mutationOptions{})
		if wantError && (err == nil || !strings.Contains(err.Error(), "为必填项")) || !wantError && err != nil {
			t.Fatalf("required=%v: %v", wantError, err)
		}
	}
	for _, value := range []any{nil, "", " \t\n"} {
		if _, err = tx.Exec(ctx, "update sys_limitvalue_group set comments=$1 where id=$2", value, id); err != nil {
			t.Fatal(err)
		}
		check(true, map[string]any{"name": "CX4_REQUIRED" + c.csrf[:6]})
	}
	check(true, map[string]any{"comments": " \t"})
	check(false, map[string]any{"comments": "补齐"})
	if _, err = tx.Exec(ctx, "update sys_limitvalue_group set comments=null where id=$1", id); err != nil {
		t.Fatal(err)
	}
	f.Modifiable = false
	check(false, map[string]any{"name": "CX4_READONLY" + c.csrf[:6]})
	f.Modifiable = true
	f.Mask = "1101111111"
	check(false, map[string]any{"name": "CX4_HIDDEN" + c.csrf[:6]})
	// A retained multi-reference uses the association set, even with an empty scalar.
	f.Mask, f.Multiple, f.Reference = "1111111111", true, 10010
	check(true, map[string]any{"name": "CX4_MULTI" + c.csrf[:6]})
	if _, err = tx.Exec(ctx, `insert into w_reference_set(column_id,owner_id) values($1,$2)`, f.ID, id); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `insert into w_reference_link(column_id,owner_id,target_table_id,target_id)
 values($1,$2,10010,10085)`, f.ID, id); err != nil {
		t.Fatal(err)
	}
	check(false, map[string]any{"name": "CX4_MULTI" + c.csrf[:6]})
}
