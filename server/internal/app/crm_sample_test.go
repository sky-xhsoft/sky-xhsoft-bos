package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestCRMQuoteFixture(t *testing.T) {
	c := newAPITest(t)
	account := c.fixtureAccount("夹具客户甲")
	contact := c.fixtureContact("夹具联系人甲")
	quote := c.fixtureID("select id from crm_quote where account_id=$1 and contact_id=$2", account, contact)
	var row map[string]any
	c.json("GET", "/data/crm_quote/"+str(quote), nil, 200, &row)
	if number(row["account_id"]) != account || fmt.Sprint(row["quote_no"]) == "" || str(row["total_amount"]) != "190.80" && str(row["total_amount"]) != "190.8" {
		t.Fatal(row)
	}
	var lines struct{ Rows []map[string]any }
	c.json("GET", "/data/crm_quote_line?parent_table=crm_quote&parent_id="+str(quote), nil, 200, &lines)
	if len(lines.Rows) != 1 || number(lines.Rows[0]["quantity"]) != 2 || number(lines.Rows[0]["line_amount"]) != 200 {
		t.Fatal(lines)
	}
}
func TestTableFilterDoesNotBlockSave(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	execSQL(t, c, "update sys_table set filter='Q4_TEST_FIELDS.QTY=1' where id=974000")
	t.Cleanup(func() { execSQL(t, c, "update sys_table set filter=null where id=974000") })
	var record struct {
		ID int64 `json:"id"`
	}
	c.json("POST", "/data/q4_test_fields", map[string]any{"name": "R6临时记录" + c.csrf[:4], "qty": 1}, 201, &record)
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from q4_test_fields where id=$1", record.ID) })
	var saved struct {
		ExitedView bool `json:"exited_view"`
	}
	c.json("PATCH", fmt.Sprintf("/data/q4_test_fields/%d", record.ID), map[string]any{"qty": 2}, 200, &saved)
	if !saved.ExitedView {
		t.Fatal("record left the filter but exited_view not reported")
	}
	var qty int
	_ = c.db.QueryRow(ctx, "select qty from q4_test_fields where id=$1", record.ID).Scan(&qty)
	if qty != 2 {
		t.Fatal("not saved", qty)
	}
}

func TestLoginModules(t *testing.T) {
	c := newAPITest(t)
	anonymous := &apiTest{t: t, app: c.app, db: c.db}
	var out struct {
		Modules []string `json:"modules"`
	}
	anonymous.json("GET", "/login/modules", nil, 200, &out)
	got := strings.Join(out.Modules, " · ")
	if got != "系统管理 · 报表分析 · 客户关系" {
		t.Fatal(got)
	}
}

func TestCRMQuoteLineEditsAndPrint(t *testing.T) {
	c := newAPITest(t)
	account := c.fixtureAccount("夹具客户甲")
	product := c.fixtureID("select id from crm_product where code='FIXTURE-P'")
	quote := c.create("crm_quote", map[string]any{"account_id": account, "valid_until": "2035-12-31T23:59:59Z"})
	lines := "/data/crm_quote_line?parent_table=crm_quote&parent_id=" + quote
	var added struct{ ID int64 }
	c.json("POST", lines, map[string]any{"line_no": 10, "product_id": product, "quantity": 2}, 201, &added)
	c.cleanup("crm_quote_line", str(added.ID))
	line := "/data/crm_quote_line/" + str(added.ID) + "?parent_table=crm_quote&parent_id=" + quote
	check := func(count, subtotal int64) string {
		t.Helper()
		var list struct{ Total int64 }
		var parent map[string]any
		c.json("GET", lines, nil, 200, &list)
		c.json("GET", "/data/crm_quote/"+quote, nil, 200, &parent)
		if list.Total != count || number(parent["subtotal"]) != subtotal {
			t.Fatalf("quote %s: %d lines, subtotal %v", quote, list.Total, parent["subtotal"])
		}
		return str(parent["quote_no"])
	}
	check(1, 200)
	c.json("PATCH", line, map[string]any{"quantity": 3}, 200, nil)
	quoteNo := check(1, 300)
	var preview struct {
		HTML string
		Rows int
	}
	c.json("POST", "/bc/print/crm_quote/preview", map[string]any{
		"mode": "O", "template": "t" + str(c.crmItem("print.quote")), "ids": []string{quote},
	}, 200, &preview)
	for _, content := range []string{quoteNo, "含税总计", "报价明细", "数量", "行金额", "300"} {
		if !strings.Contains(preview.HTML, content) {
			t.Fatalf("quote preview missing %q: %s", content, preview.HTML)
		}
	}
	c.json("DELETE", line, nil, 200, nil)
	check(0, 0)
}

func TestCRMAccountListPrint(t *testing.T) {
	c := newAPITest(t)
	template := "t" + str(c.fixtureID("select id from re_report where name='夹具客户名单' and reporttype='L'"))
	check := func(criteria map[string]any, want, excluded string) {
		t.Helper()
		criteria["mode"], criteria["template"] = "L", template
		var preview struct {
			HTML string
			Rows int
		}
		c.json("POST", "/bc/print/crm_account/preview", criteria, 200, &preview)
		if preview.Rows != 1 || !strings.Contains(preview.HTML, want) || strings.Contains(preview.HTML, excluded) {
			t.Fatalf("expected one %s in account preview: %+v", want, preview)
		}
	}
	check(map[string]any{"query": map[string]any{"filter": map[string]any{"name": "夹具客户甲"}}}, "夹具客户甲", "夹具客户乙")
	check(map[string]any{"ids": []string{str(c.fixtureAccount("夹具客户乙"))}}, "夹具客户乙", "夹具客户甲")
}
