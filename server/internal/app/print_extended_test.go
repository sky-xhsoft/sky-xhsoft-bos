package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func printUpload(c *apiTest, source, id, xml string) {
	c.t.Helper()
	c.json("PUT", "/bc/"+source+"/"+id+"/file", map[string]any{"filename": "synthetic.jrxml", "content": xml}, 200, nil)
}
func TestSourceChainAndForeground(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	name := fmt.Sprint("BC-chain-", time.Now().UnixNano())
	report := c.create("re_report", map[string]any{"name": name, "sys_table_id": "172000", "reporttype": "O"})
	cross := c.create(reportTemplate, map[string]any{"name": name, "sys_table_id": "172000", "reporttype": "P",
		"orderno": 2, "re_cxtab_category_id": c.fixtureID("select id from re_v_cxtab_category where name='客户关系分析'"), "sys_processqueue_id": 120250})
	second := c.create(reportTemplate, map[string]any{"name": name + "-second", "sys_table_id": "172000", "reporttype": "P",
		"orderno": 3, "re_cxtab_category_id": c.fixtureID("select id from re_v_cxtab_category where name='客户关系分析'"), "sys_processqueue_id": 120250})
	printUpload(c, "reports", report, printTestXML)
	printUpload(c, "templates", cross, printTestXML)
	printUpload(c, "templates", second, printTestXML)
	c.json("DELETE", "/bc/print/re_report/preference", nil, 200, nil)
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from ad_user_pref where sys_user_id=1 and module='re_report.print'")
	})
	var choices struct {
		Default   string
		Templates []printTemplateChoice
	}
	c.json("GET", "/bc/print/re_report/templates", nil, 200, &choices)
	if choices.Default != "ba"+cross {
		t.Fatal(choices)
	}
	input := map[string]any{"ids": []string{report}, "mode": "O", "format": "htm"}
	var result struct{ Template, HTML string }
	c.json("POST", "/bc/print/re_report/preview", input, 200, &result)
	if result.Template != "ba"+cross {
		t.Fatal(result.Template)
	}
	c.json("PUT", "/bc/print/re_report/preference", map[string]any{"template": "t" + report, "format": "htm"}, 200, nil)
	c.json("POST", "/bc/print/re_report/preview", input, 200, &result)
	if result.Template != "t"+report {
		t.Fatal(result.Template)
	}
	input["template"] = "ba" + second
	c.json("POST", "/bc/print/re_report/preview", input, 200, &result)
	if result.Template != "ba"+second {
		t.Fatal(result.Template)
	}
	c.json("PATCH", "/data/"+reportTemplate+"/"+second, map[string]any{"attr2": "file:///etc/passwd"}, 422, nil)
	c.json("PUT", "/bc/templates/"+second+"/file", map[string]any{"filename": "bad.jrxml", "content": "<jasperReport><image/></jasperReport>"}, 422, nil)
	if got := c.send("GET", "/bc/templates/"+second+"/file", nil); got.Code != 200 || got.Body.String() != printTestXML {
		t.Fatal(got.Body.String())
	}
	input["direct"] = true
	c.json("POST", "/bc/print/re_report/preview", input, 403, nil)
	c.json("PATCH", "/data/re_report/"+report, map[string]any{"allow_fg": "Y"}, 200, nil)
	input["template"] = "t" + report
	c.json("POST", "/bc/print/re_report/preview", input, 200, nil)
	input["parameters"] = map[string]any{"unknown": "x"}
	c.json("POST", "/bc/print/re_report/preview", input, 422, nil)
	delete(input, "parameters")
	input["direct"] = false
	input["template"] = "ba" + cross
	if _, err := c.db.Exec(ctx, "update re_v_cxtab set sys_client_id=2 where id=$1", cross); err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/bc/print/re_report/preview", input, 422, nil)
	c.json("GET", "/bc/templates/"+cross+"/file", nil, 403, nil)
	c.json("DELETE", "/data/"+reportTemplate+"/"+second, nil, 200, nil)
	var count int
	if err := c.db.QueryRow(ctx, "select count(*) from bc_ba_template_file where cxtab_id=$1", second).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}
func TestMasterSnapshotAndAutoUpdate(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	name := fmt.Sprint("BC-master-", time.Now().UnixNano())
	raw, err := os.ReadFile("../../../docs/examples/jrxml/list-master.jrxml")
	if err != nil {
		t.Fatal(err)
	}
	master := c.create("re_report", map[string]any{"name": name, "reporttype": "O", "ismaster": "Y"})
	printUpload(c, "reports", master, string(raw))
	derived := c.create("re_report", map[string]any{"name": name + "-derived",
		"sys_table_id": "172000", "reporttype": "O", "master_template_id": master,
		"auto_update": "Y"})
	c.json("POST", "/bc/reports/"+derived+"/sync", map[string]any{}, 200, nil)
	stored := c.send("GET", "/bc/reports/"+derived+"/file", nil).Body.String()
	if strings.Contains(stored, "<!--fields-->") || !strings.Contains(stored, `name="name"`) {
		t.Fatal(stored)
	}
	input := map[string]any{"ids": []string{derived}, "mode": "O", "template": "t" + derived, "format": "htm"}
	var result struct{ HTML string }
	c.json("POST", "/bc/print/re_report/preview", input, 200, &result)
	changed := strings.Replace(string(raw), "@TableDescription", "新母版标题", 1)
	printUpload(c, "reports", master, changed)
	c.json("POST", "/bc/print/re_report/preview", input, 200, &result)
	if !strings.Contains(result.HTML, "新母版标题") {
		t.Fatal("auto update not applied")
	}
	if got := c.send("GET", "/bc/reports/"+derived+"/file", nil).Body.String(); got != stored {
		t.Fatal("read wrote snapshot")
	}
	c.json("PATCH", "/data/re_report/"+derived, map[string]any{"auto_update": "N"}, 200, nil)
	c.json("POST", "/bc/print/re_report/preview", input, 200, &result)
	if strings.Contains(result.HTML, "新母版标题") {
		t.Fatal("N overwrote snapshot")
	}
	printUpload(c, "reports", derived, printTestXML)
	c.json("PATCH", "/data/re_report/"+derived, map[string]any{"auto_update": "Y"}, 200, nil)
	c.json("POST", "/bc/print/re_report/preview", input, 200, &result)
	if strings.Contains(result.HTML, "新母版标题") {
		t.Fatal("new manual upload overwritten")
	}
	c.json("POST", "/bc/reports/"+derived+"/sync", map[string]any{}, 200, nil)
	if got := c.send("GET", "/bc/reports/"+derived+"/file", nil).Body.String(); !strings.Contains(got, "新母版标题") {
		t.Fatal("sync not stored")
	}
	c.json("PATCH", "/data/re_report/"+master, map[string]any{"reporttype": "L"}, 422, nil)
	c.json("PATCH", "/data/re_report/"+derived, map[string]any{"master_template_id": derived}, 422, nil)
	c.json("POST", "/data/re_report", map[string]any{"name": name + "-bad", "ismaster": "Y", "sys_table_id": "172000"}, 422, nil)
	// A changed master with no permission must not leak through the derived report.
	if _, err = c.db.Exec(ctx, "update re_report set sys_client_id=2 where id=$1", master); err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/bc/print/re_report/preview", input, 403, nil)
	c.json("POST", "/bc/reports/"+derived+"/sync", map[string]any{}, 422, nil)
}
func TestAuthorizedSubreportAndParameterInput(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	name := fmt.Sprint("BC-child-", time.Now().UnixNano())
	child := c.create("re_report", map[string]any{"name": name + "-child", "sys_table_id": "10003", "reporttype": "S"})
	childXML := strings.ReplaceAll(printTestXML, "NAME", "DBNAME")
	printUpload(c, "reports", child, childXML)
	parent := c.create("re_report", map[string]any{"name": name, "sys_table_id": "10010", "reporttype": "O"})
	raw := `<jasperReport><parameter name="heading"><defaultValueExpression>"默认"</defaultValueExpression></parameter><field name="ID"/>
 <title><band height="20"><textField><reportElement width="500" height="20"/><textFieldExpression>$P{heading}</textFieldExpression></textField></band></title>
 <detail><band height="20"><subreport>
 <reportElement width="500" height="20"/><subreportExpression>"t` + child + `"</subreportExpression></subreport></band></detail></jasperReport>`
	printUpload(c, "reports", parent, raw)
	var parameters struct{ Parameters []map[string]any }
	c.json("GET", "/bc/print/sys_table/parameters?template=t"+parent, nil, 200, &parameters)
	if len(parameters.Parameters) != 1 || parameters.Parameters[0]["name"] != "heading" {
		t.Fatal(parameters)
	}
	input := map[string]any{"ids": []string{"172000"}, "mode": "O", "template": "t" + parent, "format": "htm", "parameters": map[string]any{"heading": "<自造标题>"}}
	var result struct{ HTML string }
	c.json("POST", "/bc/print/sys_table/preview", input, 200, &result)
	if !strings.Contains(result.HTML, "FILEURL") || !strings.Contains(result.HTML, "&lt;自造标题&gt;") || strings.Contains(result.HTML, ">DBNAME<") {
		t.Fatal("wrong parent scope", result.HTML)
	}
	var oldMask string
	if err := c.db.QueryRow(ctx, "select mask from sys_column where sys_table_id=10003 and dbname='DBNAME'").Scan(&oldMask); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_column set mask=$1 where sys_table_id=10003 and dbname='DBNAME'", oldMask)
	})
	if _, err := c.db.Exec(ctx, "update sys_column set mask=overlay(mask placing '0' from 9 for 1) where sys_table_id=10003 and dbname='DBNAME'"); err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	if _, err := c.db.Exec(ctx, "update sys_column set mask=$1 where sys_table_id=10003 and dbname='DBNAME'", oldMask); err != nil {
		t.Fatal(err)
	}
	var tabID int64
	var oldFilter *string
	if err := c.db.QueryRow(ctx, "select id,filter from sys_refbytable where sys_table_id=10010 and sys_refby_table_id=10003"+
		" and isactive='Y' order by orderno,id limit 1").Scan(&tabID,
		&oldFilter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_refbytable set filter=$2 where id=$1", tabID, oldFilter) })
	if _, err := c.db.Exec(ctx, `update sys_refbytable set filter='{"kind":"false"}' where id=$1`, tabID); err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	if _, err := c.db.Exec(ctx, "update sys_refbytable set filter=$2 where id=$1", tabID, oldFilter); err != nil {
		t.Fatal(err)
	}
	// A hidden child row is omitted through the same security scope as the object tab.
	var scope *string
	if err := c.db.QueryRow(ctx, "select filter from sys_table where id=10003").Scan(&scope); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_table set filter=$1 where id=10003", scope) })
	if _, err := c.db.Exec(ctx, `update sys_table set filter='{"kind":"false"}' where id=10003`); err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/bc/print/sys_table/preview", input, 200, &result)
	if strings.Contains(result.HTML, "FILEURL") {
		t.Fatal("child row scope bypassed")
	}
}
