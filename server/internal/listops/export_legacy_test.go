package listops

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func legacySample() ([]string, [][]ExportCell) {
	at := time.Date(2024, 4, 2, 1, 20, 9, 0, time.FixedZone("CST", 8*3600))
	header := []string{"编码", "名称", "数量", "日期", "修改时间", "可用"}
	rows := [][]ExportCell{
		{{Kind: KindText, Text: "00"}, {Kind: KindText, Text: "默认"}, {Kind: KindNumber, Number: 12},
			{Kind: KindDate, Time: at}, {Kind: KindDateTime, Time: at}, {Kind: KindText, Text: "是"}},
		{{Kind: KindText, Text: ".3956"}, {Kind: KindText}, {Kind: KindNumber, Number: 2.5},
			{Kind: KindText}, {Kind: KindText}, {Kind: KindText, Text: "否"}},
	}
	return header, rows
}

// The text formats repeat the original ExportText output byte for byte.
func TestExportTextMatchesOriginal(t *testing.T) {
	header, rows := legacySample()
	got := string(ExportText(header, rows, ","))
	want := "编码,名称,数量,日期,修改时间,可用\r\n00,默认,12.0,2024/04/02,2024/04/02,是\r\n.3956,,2.5,,,否\r\n"
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	for in, out := range map[float64]string{1: "1.0", 0: "0.0", 1e7: "1.0E7", 123456.75: "123456.75", 0.0001: "1.0E-4", -3: "-3.0"} {
		if s := javaDouble(in); s != out {
			t.Errorf("javaDouble(%v)=%s want %s", in, s, out)
		}
	}
}

func TestExportXLSAndXLSXRoundTrip(t *testing.T) {
	header, rows := legacySample()
	want := [][]string{
		{"编码", "名称", "数量", "日期", "修改时间", "可用"},
		{"00", "默认", "12", "2024-04-02", "2024-04-02 01:20:09", "是"},
		{".3956", "", "2.5", "", "", "否"},
	}
	trim := func(in [][]string) [][]string {
		out := [][]string{}
		for _, row := range in {
			r := make([]string, len(want[0]))
			copy(r, row)
			out = append(out, r)
		}
		return out
	}
	xls := XLS(header, rows)
	sheet, err := parseXLS(xls)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Name != "download" || !reflect.DeepEqual(trim(sheet.Rows), want) {
		t.Fatalf("xls %s %q", sheet.Name, sheet.Rows)
	}
	xlsx, err := ExportXLSX(header, rows)
	if err != nil {
		t.Fatal(err)
	}
	sheet, err = parseXLSX(xlsx)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Name != "download" || !reflect.DeepEqual(trim(sheet.Rows), want) {
		t.Fatalf("xlsx %s %q", sheet.Name, sheet.Rows)
	}
	if dir := os.Getenv("XHSKY_EXPORT_SAMPLES"); dir != "" {
		_ = os.WriteFile(filepath.Join(dir, "sample.xls"), xls, 0o644)
		_ = os.WriteFile(filepath.Join(dir, "sample.xlsx"), xlsx, 0o644)
	}
}

// Large sheets exercise CONTINUE records in the shared string table and DIFAT sectors
// (more than 109 FAT sectors, i.e. a workbook stream over 7 MB).
func TestExportXLSLargeSheet(t *testing.T) {
	header := []string{"编码", "说明"}
	rows := make([][]ExportCell, 5000)
	base := []rune(strings.Repeat("长文本", 700))
	for i := range rows {
		rows[i] = []ExportCell{{Kind: KindText, Text: fmt.Sprintf("C%05d", i)}, {Kind: KindText, Text: fmt.Sprintf("%d", i) + string(base[:1200+i%900])}}
	}
	data := XLS(header, rows)
	if len(data) <= 7<<20 {
		t.Fatalf("workbook only %d bytes; DIFAT not exercised", len(data))
	}
	sheet, err := parseXLS(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sheet.Rows) != 5001 || sheet.Rows[4321][0] != "C04320" || sheet.Rows[4321][1] != rows[4320][1].Text {
		t.Fatal("large sheet content differs", len(sheet.Rows))
	}
}

func TestExportFilename(t *testing.T) {
	if name, err := ExportFilename(" M_UNIT11212355 ", "xlsx"); err != nil || name != "M_UNIT11212355.xlsx" {
		t.Fatal(name, err)
	}
	for _, bad := range []string{"", "a/b", `a\b`, "..", "a:b"} {
		if _, err := ExportFilename(bad, "csv"); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

// The import template is an XLS file with the field names as the header row; required
// fields are flagged and the first row is frozen. It must round-trip through the parser.
func TestImportTemplateXLS(t *testing.T) {
	headers := []string{"编码", "名称", "数量", "修改时间"}
	required := []bool{true, true, false, false}
	data := XLSTemplate("SYS_DW_TOOLS", headers, required)
	sheet, err := parseXLS(data)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Name != "SYS_DW_TOOLS" || len(sheet.Rows) != 1 || strings.Join(sheet.Rows[0], "|") != strings.Join(headers, "|") {
		t.Fatalf("template %s %q", sheet.Name, sheet.Rows)
	}
	if dir := os.Getenv("XHSKY_EXPORT_SAMPLES"); dir != "" {
		_ = os.WriteFile(filepath.Join(dir, "template.xls"), data, 0o644)
	}
}

func TestExportTabAndXLSXPrecision(t *testing.T) {
	for _, sep := range []string{"TAB", "Tab", "tab", `\t`, "\t", " "} {
		if got := string(ExportText([]string{"a", "b"}, [][]ExportCell{{{Text: "x"}, {Text: "y"}}}, sep)); got != "a"+sep+"b\r\nx"+sep+"y\r\n" {
			t.Fatalf("%q produced %q", sep, got)
		}
	}
	values := []string{"9223372036854775807", "-0.123456789012345678901", "00123", "12345.25", "1e-310", "1e20", "12.34000000000000", "123456789012345.600000", "1000000000000000.0000"}
	row := make([]ExportCell, len(values))
	for i, raw := range values {
		if i == 2 {
			row[i] = ExportValue(FieldSpec{Type: "text"}, raw, nil, false)
		} else {
			row[i] = ExportValue(FieldSpec{Type: "number"}, json.Number(raw), nil, false)
		}
	}
	file, err := ExportXLSX(values, [][]ExportCell{row})
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	part, err := z.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer part.Close()
	xml, err := io.ReadAll(part)
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range values {
		want := fmt.Sprintf(`r="%s2" s="4" t="inlineStr"><is><t>%s</t>`, ExcelColumn(i), value)
		switch i {
		case 3:
			want = `r="D2" s="5" t="n"><v>12345.25</v>`
		case 6:
			want = `r="G2" s="5" t="n"><v>12.34</v>`
		}
		if !bytes.Contains(xml, []byte(want)) {
			t.Fatalf("missing %s in %s", want, xml)
		}
	}
}
