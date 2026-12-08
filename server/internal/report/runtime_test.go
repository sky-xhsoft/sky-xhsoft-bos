package report

import (
	"strings"
	"testing"
)

func TestFormulaGrammarAndDependency(t *testing.T) {
	for _, formula := range []string{"=pg_sleep(1)", "=A;select 1", "=x.y", "=A[0]", "=1e999", "=0xFF", "=A%2", "SUM(AMOUNT)", "=\"hello\""} {
		if _, err := FormulaSQL(formula, func(string) (string, error) { return "sum(v0)", nil }); err == nil {
			t.Fatal("unsafe", formula)
		}
	}
	facts := []Fact{{ColumnID: 1, ValueName: "TOTAL", Function: "SUM"}, {ValueName: "RATIO", UserFact: "=(TOTAL + 1)/2"}}
	expressions, err := FactExpressions(facts, map[int64]string{1: "v0"})
	if err != nil || !strings.Contains(expressions[1], "nullif") {
		t.Fatal(expressions, err)
	}
	facts[1].UserFact = "=RATIO+1"
	if _, err = FactExpressions(facts, map[int64]string{1: "v0"}); err == nil {
		t.Fatal("cycle")
	}
	facts[1].UserFact = "=HIDDEN+1"
	if _, err = FactExpressions(facts, map[int64]string{1: "v0"}); err == nil {
		t.Fatal("hidden dependency")
	}
}
func TestRecognizeXMLNeverResolvesCodeOrEntities(t *testing.T) {
	xml := `<jasperReport><parameter name="日期" class="java.sql.Date"/><parameter name="REPORT_CONNECTION" class=` +
		`"java.sql.Connection"/><parameter name="hidden" isForPrompting="false" class="java.lang.Object"/><pa` +
		`rameter name="amount" class="java.math.BigDecimal"><defaultValueExpression>Runtime.exec("bad")</defa` +
		`ultValueExpression></parameter></jasperReport>`
	out, err := RecognizeParameters(xml)
	if err != nil || len(out) != 2 || out[0].Type != "D" || out[1].Default != "" {
		t.Fatal(out, err)
	}
	for _, bad := range []string{"",
		`<!DOCTYPE foo [<!ENTITY x SYSTEM "file:///etc/passwd">]><jasperReport/>`,
		`<jasperReport/><jasperReport/>`,
		`<jasperReport><parameter name="BAD NAME" class="java.lang.String"/></jasperReport>`,
		`<jasperReport><parameter name="A" class="java.lang.String"/><parameter name="a" class="java.lang.Str` +
			`ing"/></jasperReport>`} {
		if _, err = RecognizeParameters(bad); err == nil {
			t.Fatal("invalid XML accepted", bad)
		}
	}
}
