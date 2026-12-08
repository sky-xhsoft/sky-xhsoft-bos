package jrxml

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `<jasperReport name="受控样例" pageWidth="595" pageHeight="842">
<parameter name="heading"><defaultValueExpression>"标题"</defaultValueExpression></parameter>
<queryString>select secret from private where id=$P!{objectid}</queryString>
<field name="NAME"/><field name="QTY"/>
<variable name="sum1" class="java.math.BigDecimal" resetType="Report" calculation="Sum"><variableExpression>$F{QTY}</variableExpression></variable>
<title>
<band height="30">
<textField>
<reportElement x="0" y="0" width="200" height="25"/>
<textElement>
<font size="16" isBold="true"/>
</textElement>
<textFieldExpression>$P{heading}</textFieldExpression>
</textField>
</band>
</title>
<pageHeader><band height="20"><staticText><reportElement x="0" y="0" width="200" height="20"/><text>页眉</text></staticText></band></pageHeader>
<columnHeader><band height="20"><staticText><reportElement x="0" y="0" width="200" height="20"/><text>名称</text></staticText></band></columnHeader>
<detail>
<band height="20">
<textField>
<reportElement x="0" y="0" width="200" height="20"/>
<textFieldExpression>$F{NAME} + ":" + $F{QTY}</textFieldExpression>
</textField>
</band>
</detail>
<summary>
<band height="20">
<textField>
<reportElement x="0" y="0" width="200" height="20"/>
<textFieldExpression>"合计:" + $V{sum1} + " 条数:" + $V{REPORT_COUNT}</textFieldExpression>
</textField>
</band>
</summary>
</jasperReport>`

func TestJRXMLControlledRender(t *testing.T) {
	report, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	output, err := report.Render([]map[string]any{{"name": "<script>alert(1)</script>", "qty": json.Number("0.1")}, {"name": "乙", "qty": json.Number("0.2")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"&lt;script&gt;", "合计:0.3 条数:2", "data-band=\"title\"", "data-band=\"pageHeader\"", "data-band=\"columnHeader\""} {
		if !strings.Contains(output, want) {
			t.Fatal("missing", want)
		}
	}
	if strings.Contains(output, "<script>") || strings.Contains(output, "select secret") {
		t.Fatal("executable content leaked")
	}
	if len(report.Warnings) != 2 {
		t.Fatal(report.Warnings)
	}
	if _, err = report.Render([]map[string]any{{"name": "仅名称"}}, nil); err == nil {
		t.Fatal("missing field not rejected")
	}
}
func TestJRXMLRejectUnsupported(t *testing.T) {
	for _, raw := range []string{
		`<!DOCTYPE jasperReport SYSTEM "file:///etc/passwd"><jasperReport/>`,
		`<jasperReport><image/></jasperReport>`, `<jasperReport><detail><band><subreport/></band></detail></jasperReport>`,
		`<jasperReport><group/></jasperReport>`, `<jasperReport><style/></jasperReport>`,
		strings.Replace(sample, `$F{NAME} + ":" + $F{QTY}`, `Runtime.getRuntime().exec("x")`, 1),
		strings.Replace(sample, `<textField>`, `<textField evaluationTime="Page">`, 1),
		strings.Replace(sample, `<reportElement x="0"`, `<reportElement positionType="Float" x="0"`, 1),
		strings.Replace(sample, `height="30"`, `height="-1"`, 1),
		`<jasperReport/><jasperReport/>`, strings.Repeat("x", MaxBytes+1),
	} {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Fatalf("accepted %.100s", raw)
		}
	}
}
func TestJRXMLObjectsResetVariables(t *testing.T) {
	report, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := report.RenderObjects([]map[string]any{{"id": 1, "name": "一", "qty": 2}, {"id": 2, "name": "二", "qty": 3}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(raw, "<!doctype") != 1 || !strings.Contains(raw, "合计:2 条数:1") || !strings.Contains(raw, "合计:3 条数:1") {
		t.Fatal(raw)
	}
}
func TestExpressionBoundary(t *testing.T) {
	for _, raw := range []string{`$P!{sql}`, `$F{x}.toString()`, `new Date()`, `"x"; alert(1)`} {
		if _, err := compile(raw); err == nil {
			t.Fatal("accepted", raw)
		}
	}
	expr, err := compile(`"a+b" + "\"" + $P{x}`)
	if err != nil {
		t.Fatal(err)
	}
	v, err := expr.eval(environment{params: map[string]any{"x": "<&"}})
	if err != nil || v != `a+b"<&` {
		t.Fatal(v, err)
	}
}

// The variable is copied verbatim from the archived B_PO / M_IN family evidence.
// This is an evidence-derived fixture, not a claim that the full original template is supported.
func TestArchivedVariableEvidence(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "variable-evidence.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Attributes  map[string]string             `json:"attributes"`
		Expressions []struct{ Type, Text string } `json:"expressions"`
	}
	if err = json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if v.Attributes["calculation"] != "Sum" || v.Expressions[0].Text != "$F{QTY}" {
		t.Fatal(v)
	}
	if _, err = compile(v.Expressions[0].Text); err != nil {
		t.Fatal(err)
	}
}

func TestDocumentedTemplate(t *testing.T) {
	data, err := os.ReadFile("../../../docs/examples/jrxml/ad-table.jrxml")
	if err != nil {
		t.Fatal(err)
	}
	report, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	output, err := report.Render([]map[string]any{{"name": "SYS_TABLE", "description": "表"}}, nil)
	if err != nil || !strings.Contains(output, "SYS_TABLE / 表") {
		t.Fatal(err, output)
	}
}

func TestDecimalResourceBound(t *testing.T) {
	for _, v := range []string{"1e1000000000", "1/0", strings.Repeat("9", 257)} {
		if _, ok := decimal(v); ok {
			t.Fatal("unbounded numeric input accepted")
		}
	}
}
