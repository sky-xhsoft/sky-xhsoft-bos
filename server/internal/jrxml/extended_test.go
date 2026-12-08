package jrxml

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestSyntheticGroupingPagesStylesAndFormats(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/examples/jrxml/grouped-pages.jrxml")
	if err != nil {
		t.Fatal(err)
	}
	r, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	rows := []map[string]any{}
	for i := 0; i < 6; i++ {
		category := "甲"
		if i >= 3 {
			category = "乙"
		}
		rows = append(rows, map[string]any{"category": category, "name": fmt.Sprint("产品", i), "qty": json.Number("1000.25"), "day": "2026-11-12"})
	}
	out, err := r.Render(rows, map[string]any{"heading": "<script>title</script>"})
	if err != nil {
		t.Fatal(err)
	}
	pages := strings.Count(out, `class="page"`)
	if pages < 3 || strings.Count(out, "重复页眉") != pages || strings.Count(out, "重复列脚") != pages {
		t.Fatal("pagination", pages, out)
	}
	for _, want := range []string{"小计:3000.75", "总计:6001.5", "1,000.25",
		"2026-11-12", "条数:6/6 最后:产品5", "&lt;script&gt;title&lt;/script&gt;",
		"border:1pt solid currentColor", "font-weight:bold", "justify-content:center",
		fmt.Sprint("末页:", pages)} {
		if !strings.Contains(out, want) {
			t.Fatal("missing", want)
		}
	}
	if strings.Count(out, "小计:3000.75") != 2 {
		t.Fatal("group reset")
	}
	if len(r.Parameters()) != 3 {
		t.Fatal(r.Parameters())
	}
	if err = r.ValidateParameters(map[string]any{"factor": "3.5", "show": false}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []map[string]any{{"factor": "1e9999"}, {"show": "yes"}, {"objectid": "9"}, {"unknown": "x"}} {
		if r.ValidateParameters(p) == nil {
			t.Fatal(p)
		}
	}
}
func TestSafeExpressionOperators(t *testing.T) {
	for raw, want := range map[string]string{`(2 + 3) * 4 - 5 / 2`: "17.5",
		`7 % 3`: "1", `true ? "yes" : 1/0`: "yes", `false && 1/0`: "false",
		`true || $F{missing}`: "true", `!(2 >= 3) && 2 != 3`: "true", `-3 + +2`: "-1",
		`null == null`: "true", `2 <= 2 ? 1 : 0`: "1"} {
		expr, err := compile(raw)
		if err != nil {
			t.Fatal(raw, err)
		}
		got, err := expr.eval(environment{})
		if err != nil || cell(got) != want {
			t.Fatal(raw, got, err)
		}
	}
	for _, raw := range []string{"1/0", "1%0", "1%0.5", "1 && true", `$F{missing}`,
		"9999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999 * " + strings.Repeat("9",
			200)} {
		e, err := compile(raw)
		if err == nil {
			_, err = e.eval(environment{})
		}
		if err == nil {
			t.Fatal(raw)
		}
	}
	for _, raw := range []string{"", "(", "1+", "true ? 1 :", "1..2", strings.Repeat("(", 34) + "1" + strings.Repeat(")", 34), `"bad`, "System.exit(0)"} {
		if _, err := compile(raw); err == nil {
			t.Fatal(raw)
		}
	}
}
func TestSyntheticSubreportAndLimits(t *testing.T) {
	parent := `<jasperReport>
<field name="ID"/>
<detail>
<band height="20">
<subreport>
<reportElement x="0" y="0" width="500" height="20"/>
<subreportParameter name="title">
<subreportParameterExpression>"子表"</subreportParameterExpression>
</subreportParameter>
<subreportExpression>"t7"</subreportExpression>
</subreport>
</band>
</detail>
</jasperReport>`
	r, err := Parse([]byte(parent))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Render([]map[string]any{{"id": 1}}, nil); err == nil {
		t.Fatal("loader required")
	}
	r.LoadSubreport = func(ref string, row map[string]any, params map[string]any) (*Report, []map[string]any, error) {
		if ref != "t7" || row["id"] != 1 || params["title"] != "子表" {
			t.Fatal(ref, row, params)
		}
		child, err := Parse([]byte(`<jasperReport>
<noData>
<band height="20">
<staticText>
<reportElement width="50" height="20"/>
<text>无明细</text>
</staticText>
</band>
</noData>
</jasperReport>`))
		return child, nil, err
	}
	out, err := r.Render([]map[string]any{{"id": 1}}, nil)
	if err != nil || !strings.Contains(out, "无明细") {
		t.Fatal(out, err)
	}
	r.LoadSubreport = func(_ string, _ map[string]any, _ map[string]any) (*Report, []map[string]any, error) {
		return r, []map[string]any{{"id": 1}}, nil
	}
	if _, err = r.Render([]map[string]any{{"id": 1}}, nil); err == nil {
		t.Fatal("recursive budget")
	}
	tall, _ := Parse([]byte(`<jasperReport pageHeight="100"><detail><band height="90"/></detail></jasperReport>`))
	if _, err = tall.Render([]map[string]any{{}}, nil); err == nil {
		t.Fatal("tall band")
	}
}
func TestMasterExpansionAndFormatBoundaries(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/examples/jrxml/list-master.jrxml")
	if err != nil {
		t.Fatal(err)
	}
	out, err := ExpandMaster(raw, MasterContext{Name: `a"<b`, Description: "<&", Fields: []MasterField{{"name", "名称<&"}}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	html, err := r.Render([]map[string]any{{"name": "safe"}}, nil)
	if err != nil || !strings.Contains(html, "名称&lt;&amp;") {
		t.Fatal(html, err)
	}
	if _, err = ExpandMaster([]byte(`<jasperReport name="@bad"/>`), MasterContext{Fields: []MasterField{{"id", "ID"}}}); err == nil {
		t.Fatal("unknown marker")
	}
	for _, c := range []struct{ value, pattern, want string }{{"-1234.5",
		"#,##0.00", "-1,234.50"}, {"1.2", "0.0##", "1.2"}, {"2026-11-12T10:20:30Z",
		"yyyyMMdd", "20261112"}} {
		got, err := formatValue(c.value, c.pattern)
		if err != nil || got != c.want {
			t.Fatal(got, err)
		}
	}
	if _, err = formatValue("invalid", "yyyy-MM-dd"); err == nil {
		t.Fatal("date")
	}
	for _, raw := range []string{`<jasperReport><image/></jasperReport>`,
		`<jasperReport><style name="a" style="a"/><detail><band height="1"><staticText><reportElement style="a"/></staticText></band></detail></jasperReport>`,
		`<jasperReport><parameter name="x" class="java.sql.Connection"/></jasperReport>`} {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Fatal(raw)
		}
	}
}

func TestSubreportPaginationKeepsParentHeader(t *testing.T) {
	raw := `<jasperReport pageHeight="100"><field name="ID"/>
 <pageHeader><band height="20"><textField><reportElement width="500" height="20"/>
 <textFieldExpression>"父" + $F{ID}</textFieldExpression></textField></band></pageHeader>
 <detail><band height="20"><subreport><reportElement width="500" height="20"/>
 <subreportExpression>"t2"</subreportExpression></subreport></band></detail></jasperReport>`
	r, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	r.LoadSubreport = func(_ string, _ map[string]any, _ map[string]any) (*Report, []map[string]any, error) {
		child, err := Parse([]byte(`<jasperReport><detail><band height="20"/></detail></jasperReport>`))
		return child, []map[string]any{{"other": 1}, {"other": 2}, {"other": 3}, {"other": 4}, {"other": 5}}, err
	}
	out, err := r.Render([]map[string]any{{"id": 17}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, "父17") != 3 {
		t.Fatal("header used child/final-row environment", out)
	}
}
func TestTypedNumericParameterAndNoSQLMasterExpansion(t *testing.T) {
	r, err := Parse([]byte(`<jasperReport><parameter name="amount" class="java.math.BigDecimal"/>
 <detail><band height="20"><textField><reportElement width="100" height="20"/>
 <textFieldExpression>$P{amount}+1</textFieldExpression></textField></band></detail></jasperReport>`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render([]map[string]any{{}}, map[string]any{"amount": "2.5"})
	if err != nil || !strings.Contains(out, ">3.5<") {
		t.Fatal(out, err)
	}
	if _, err = ExpandMaster([]byte(`<jasperReport><!--relate_tables--></jasperReport>`), MasterContext{}); err == nil {
		t.Fatal("legacy dynamic subreport expansion")
	}
}

func TestSyntheticObjectMasterInitialAndConditionalBands(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/examples/jrxml/object-master.jrxml")
	if err != nil {
		t.Fatal(err)
	}
	expanded, err := ExpandMaster(raw, MasterContext{Name: "对象母版", Fields: []MasterField{{"name", "名称"}, {"qty", "数量"}}})
	if err != nil {
		t.Fatal(err)
	}
	report, err := Parse(expanded)
	if err != nil {
		t.Fatal(err)
	}
	out, err := report.Render([]map[string]any{{"name": "对象甲", "qty": 3}}, nil)
	if err != nil || !strings.Contains(out, "对象甲") {
		t.Fatal(out, err)
	}
	raw = []byte(`<jasperReport><field name="QTY"/><variable name="sum" calculation="Sum">
 <initialValueExpression>2</initialValueExpression><variableExpression>$F{QTY}</variableExpression></variable>
 <detail><band height="20"><printWhenExpression>false</printWhenExpression>
 <staticText><reportElement width="100" height="20"/><text>不显示</text></staticText></band></detail>
 <summary><band height="20"><textField><reportElement width="100" height="20"/>
 <textFieldExpression>$V{sum}</textFieldExpression></textField></band></summary></jasperReport>`)
	report, err = Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	out, err = report.Render([]map[string]any{{"qty": nil}, {"qty": 3}}, nil)
	if err != nil || strings.Contains(out, "不显示") || !strings.Contains(out, ">5<") {
		t.Fatal(out, err)
	}
}
