package listops

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"
)

func TestWorkbook_TextRoundTripPrecisionFirstSheet(t *testing.T) {
	rows := [][]string{{"name", "code", "description"}, {"中文", "00123", "引号\"与,逗号\n换行"}, {"long", "12345678901234567890.123", "=not-a-formula"}}
	csv, err := CSV(rows, ';')
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseFile("data.csv", csv, ';')
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Rows) != 3 || parsed.Rows[1][2] != rows[1][2] || parsed.Rows[2][1] != rows[2][1] || parsed.LineNumbers[2] != 4 {
		t.Fatal(parsed)
	}
	xlsx, err := XLSX(rows)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err = ParseFile("book.xlsx", xlsx, ',')
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Name != "数据" || parsed.Rows[1][1] != "00123" || parsed.Rows[2][1] != rows[2][1] {
		t.Fatal(parsed)
	}
	z, _ := zip.NewReader(bytes.NewReader(xlsx), int64(len(xlsx)))
	for _, f := range z.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			r, _ := f.Open()
			raw, _ := io.ReadAll(r)
			r.Close()
			if strings.Contains(string(raw), "<f>") {
				t.Fatal("export executed an Excel formula")
			}
		}
	}
	if _, err = ParseFile("bad.xls", []byte("text disguised as xls"), ','); err == nil {
		t.Fatal("fake XLS accepted")
	}
	if _, err = ParseFile("big.csv", make([]byte, MaxUploadBytes+1), ','); err == nil {
		t.Fatal("upload limit ignored")
	}
}
func TestFormula_DecimalNullSQLAndDates(t *testing.T) {
	fields := []FieldSpec{{Key: "amount",
		Label:  "金额",
		Type:   "number",
		Read:   true,
		Modify: true},
		{Key: "secret",
			Label: "私密",
			Type:  "number",
			Read:  false}}
	old := map[string]any{"__old": "0.1", "amount": "12345678901234567890.1"}
	for expression, want := range map[string]string{"${OLD*3}": "0.3", "${OLD.金额+0.2}": "12345678901234567890.3", "${(OLD+1)*2}": "2.2"} {
		got, err := Formula(expression, old, fields, time.Now())
		if err != nil || got != want {
			t.Fatal(expression, got, err)
		}
	}
	now := time.Date(2024, 2, 28, 0, 0, 0, 0, time.UTC)
	got, err := Formula("${sysdate+1}", old, fields, now)
	if err != nil || got != "2024-02-29" {
		t.Fatal(got, err)
	}
	for _, expr := range []string{"${OLD/0}", "${OLD/3}", "${SQL(1)}", "${OLD.secret}", "${os.exec}", "select * from x"} {
		if _, err := Formula(expr, old, fields, now); err == nil {
			t.Fatal("unsafe or imprecise formula accepted", expr)
		}
	}
}
func TestPortal_FilterNotSQLAndPrintEscapesHTML(t *testing.T) {
	filter, err := PortalFilter("SYS_DW_TOOLS.NAME='a' AND SYS_DW_TOOLS.OWNERID=$USER_ID$", "sys_dw_tools", 7)
	if err != nil || filter["name"] != "a" || filter["ownerid"] != int64(7) {
		t.Fatal(filter, err)
	}
	for _, raw := range []string{"1=1", "name=(select password from sys_users)", "OTHER.NAME='a'", "NAME='a' OR 1=1"} {
		if _, err := PortalFilter(raw, "sys_dw_tools", 7); err == nil {
			t.Fatal("raw SQL accepted", raw)
		}
	}
	html, err := RenderPrint("<script>x</script>", "portrait", []string{"名称"}, [][]string{{"<img onerror=x>"}})
	if err != nil || strings.Contains(string(html), "<script>") || strings.Contains(string(html), "<img onerror") {
		t.Fatal(string(html), err)
	}
}

func TestFormulaRecordsResolvedInputs(t *testing.T) {
	fields := []FieldSpec{
		{Key: "amount", Type: "number", Read: true, Modify: true},
		{Key: "linked_amount", Label: "关联金额", Type: "number", Read: true, Linked: true},
	}
	inputs := map[string][]string{}
	draft, err := assign(map[string]any{"amount": 1, "linked_amount": 3}, map[string]Assignment{
		"amount": {Mode: "formula", Value: "${OLD+OLD.关联金额+OLD.linked_amount}"},
	}, fields, time.Now(), inputs)
	if err != nil || draft["amount"] != "7" || strings.Join(inputs["amount"], ",") != "amount,linked_amount" {
		t.Fatal("dependency keys must match the evaluated source fields", draft, inputs, err)
	}
}
