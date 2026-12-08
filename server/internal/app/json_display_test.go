package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestJSONDisplayValidation(t *testing.T) {
	field := Field{Label: "内容", Type: "text", DisplayType: "json"}
	for _, value := range []string{"", "{}", `[1,true,null,"中文"]`, "false", "0", `"文本"`, " {\n\"a\":1\n} "} {
		got, err := validateType(field, value)
		if err != nil || got != value {
			t.Fatalf("valid %q: %v, %v", value, got, err)
		}
	}
	for _, value := range []string{" ", "{", `{"a":1,}`, "{}{}", "<script>", `{"a":NaN}`} {
		_, err := validateType(field, value)
		if err == nil || !strings.Contains(err.Error(), "不是有效的 JSON：第") {
			t.Fatalf("invalid %q: %v", value, err)
		}
	}
	field.DisplayType = "textarea"
	if _, err := validateType(field, "{bad"); err != nil {
		t.Fatal("ordinary text changed:", err)
	}
}

func TestJSONDisplaySave(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var columnID int64
	var displayType *string
	var nullable *string
	if err := c.db.QueryRow(ctx, `select id,displaytype,nullable from sys_column
 where sys_table_id=10005 and dbname='COMMENTS'`).Scan(&columnID, &displayType, &nullable); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := c.db.Exec(ctx, "update sys_column set displaytype=$1,nullable=$2 where id=$3", displayType, nullable, columnID); err != nil {
			t.Error(err)
		}
	})
	// The metadata editor's option group must accept json (migration 0852).
	var options struct {
		Rows []map[string]any `json:"rows"`
	}
	c.json("GET", `/data/sys_limitvalue?filter={"sys_limitvalue_group_id":144,"value":"json"}`, nil, 200, &options)
	// The text filter matches substrings, so other display types containing "json" (H6 1054's
	// multi-ref-json) are returned too; exactly one option must be "json" itself.
	var jsonOptions []map[string]any
	for _, row := range options.Rows {
		if row["value"] == "json" {
			jsonOptions = append(jsonOptions, row)
		}
	}
	if len(jsonOptions) != 1 || jsonOptions[0]["description"] != "JSON" {
		t.Fatalf("json option: %+v", options)
	}
	c.json("PATCH", fmt.Sprintf("/data/sys_column/%d", columnID), map[string]any{"displaytype": "json"}, 200, nil)
	var model Model
	c.json("GET", "/meta/sys_limitvalue_group", nil, 200, &model)
	if f := model.field("comments"); f == nil || f.DisplayType != "json" {
		t.Fatalf("json model: %+v", f)
	}
	id := c.create("sys_limitvalue_group", map[string]any{"name": "CX JSON保存校验", "comments": `{"items":[1,true,null]}`})
	for _, value := range []any{"{bad", " ", "{}{}"} {
		response := c.send("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": value})
		if response.Code != 422 || !strings.Contains(response.Body.String(), "不是有效的 JSON：") {
			t.Fatalf("invalid save: %d %s", response.Code, response.Body)
		}
	}
	var row map[string]any
	c.json("GET", "/data/sys_limitvalue_group/"+id, nil, 200, &row)
	if row["comments"] != `{"items":[1,true,null]}` {
		t.Fatalf("invalid write changed data: %+v", row)
	}
	if row["ownerid_label"] == nil || row["modifierid_label"] == nil {
		t.Fatalf("audit names missing: %+v", row)
	}
	for _, value := range []any{"", nil, `false`, `["甲",2]`} {
		c.json("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": value}, 200, nil)
	}
	if _, err := c.db.Exec(ctx, "update sys_column set nullable='N' where id=$1", columnID); err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{"", nil} {
		response := c.send("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": value})
		if response.Code != 422 || !strings.Contains(response.Body.String(), "为必填项") {
			t.Fatalf("required JSON: %d %s", response.Code, response.Body)
		}
	}
}
