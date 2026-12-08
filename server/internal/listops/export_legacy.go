package listops

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Export as the original system's list export (更多 → 导出): the whole query result, the
// list's columns without the ID, references by their display key, option values by
// description, a header row, and four file types written the way POI and ExportText did.

const (
	ExportQuotaBytes = 200 << 20 // export.quota shown in the original export directory
	XLSXMaxRows      = 1048575   // data rows after the header row
)

type CellKind int

const (
	KindText CellKind = iota
	KindNumber
	KindDate
	KindDateTime
)

type ExportCell struct {
	Kind   CellKind
	Text   string
	Number float64
	Time   time.Time
}

// dateOnly drops the time of day, as JDBC getDate did for DATE columns.
func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// excelSerial converts the wall-clock time to an Excel 1900-system serial.
func excelSerial(t time.Time) float64 {
	wall := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	return wall.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24
}

// ExportValue types one query value; label is the reference display key or option description.
func ExportValue(f FieldSpec, value any, label any, hasLabel bool) ExportCell {
	if hasLabel && (f.Reference > 0 || f.OptionGroup > 0) {
		return ExportCell{Kind: KindText, Text: CellText(label)}
	}
	if value == nil {
		return ExportCell{Kind: KindText}
	}
	switch f.Type {
	case "number":
		raw := CellText(value)
		if n, err := strconv.ParseFloat(raw, 64); err == nil {
			return ExportCell{Kind: KindNumber, Number: n, Text: raw}
		}
	case "date":
		s := CellText(value)
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
			if t, err := time.Parse(layout, s); err == nil {
				if f.DateTime {
					return ExportCell{Kind: KindDateTime, Time: t}
				}
				return ExportCell{Kind: KindDate, Time: t}
			}
		}
	}
	return ExportCell{Kind: KindText, Text: CellText(value)}
}

// javaDouble formats like java.lang.Double.toString, which ExportText appended for numbers.
func javaDouble(d float64) string {
	if d == 0 {
		if math.Signbit(d) {
			return "-0.0"
		}
		return "0.0"
	}
	abs := math.Abs(d)
	if abs >= 1e-3 && abs < 1e7 {
		s := strconv.FormatFloat(d, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	s := strconv.FormatFloat(d, 'E', -1, 64)
	mantissa, exp, _ := strings.Cut(s, "E")
	if !strings.Contains(mantissa, ".") {
		mantissa += ".0"
	}
	n, _ := strconv.Atoi(exp)
	return mantissa + "E" + strconv.Itoa(n)
}

// Excel keeps 15 significant decimal digits. Keep the original decimal spelling
// for longer values and for numbers outside Excel's normalized numeric range.
func xlsxNumberAsText(cell ExportCell) bool {
	raw := strings.TrimLeft(cell.Text, "+-")
	mantissa, _, _ := strings.Cut(strings.ToLower(raw), "e")
	if strings.Contains(mantissa, ".") {
		mantissa = strings.TrimRight(mantissa, "0")
	}
	digits := strings.TrimLeft(strings.ReplaceAll(mantissa, ".", ""), "0")
	return len(digits) > 15 || (raw != "" && math.Abs(cell.Number) >= 1e15) || math.IsNaN(cell.Number) ||
		(digits != "" && math.Abs(cell.Number) < 2.2250738585072014e-308)
}

// ExportText writes UTF-8 without BOM, CRLF line ends and the separator between values,
// without quoting; dates (also date-times) as yyyy/MM/dd and numbers as Java doubles.
func ExportText(header []string, rows [][]ExportCell, separator string) []byte {
	var b bytes.Buffer
	b.WriteString(strings.Join(header, separator))
	b.WriteString("\r\n")
	for _, row := range rows {
		for i, v := range row {
			if i > 0 {
				b.WriteString(separator)
			}
			switch v.Kind {
			case KindNumber:
				b.WriteString(javaDouble(v.Number))
			case KindDate, KindDateTime:
				b.WriteString(v.Time.Format("2006/01/02"))
			default:
				b.WriteString(v.Text)
			}
		}
		b.WriteString("\r\n")
	}
	return b.Bytes()
}

// ExportXLSX writes the original SXSSF layout: one "download" sheet, inline strings with
// the text format, General numbers and real dates in yyyy-MM-dd / yyyy-MM-dd hh:mm:ss.
func ExportXLSX(header []string, rows [][]ExportCell) ([]byte, error) {
	const (
		sDateTime = 3
		sText     = 4
		sNumber   = 5
		sDate     = 2
	)
	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><dimension ref="A1"/>` +
		`<sheetViews><sheetView workbookViewId="0" tabSelected="true"/></sheetViews>` +
		`<sheetFormatPr defaultRowHeight="15.0"/><sheetData>` + "\n")
	text := func(ref string, s string) {
		fmt.Fprintf(&sheet, `<c r="%s" s="%d" t="inlineStr"><is><t>%s</t></is></c>`, ref, sText, xmlText(s))
	}
	sheet.WriteString(`<row r="1">` + "\n")
	for c, h := range header {
		text(ExcelColumn(c)+"1", h)
	}
	sheet.WriteString("</row>\n")
	for r, row := range rows {
		n := strconv.Itoa(r + 2)
		fmt.Fprintf(&sheet, `<row r="%s">`+"\n", n)
		for c, v := range row {
			ref := ExcelColumn(c) + n
			switch v.Kind {
			case KindNumber:
				if xlsxNumberAsText(v) {
					text(ref, v.Text)
					continue
				}
				fmt.Fprintf(&sheet, `<c r="%s" s="%d" t="n"><v>%s</v></c>`, ref, sNumber, excelNumberText(v.Number))
			case KindDate:
				fmt.Fprintf(&sheet, `<c r="%s" s="%d" t="n"><v>%s</v></c>`, ref, sDate, excelNumberText(excelSerial(dateOnly(v.Time))))
			case KindDateTime:
				fmt.Fprintf(&sheet, `<c r="%s" s="%d" t="n"><v>%s</v></c>`, ref, sDateTime, excelNumberText(excelSerial(v.Time)))
			default:
				if v.Text != "" {
					text(ref, v.Text)
				}
			}
		}
		sheet.WriteString("</row>\n")
	}
	sheet.WriteString(`</sheetData><pageMargins bottom="0.75" footer="0.3" header="0.3" left="0.7" right="0.7" top="0.75"/></worksheet>`)
	ns := `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
	files := []struct{ name, body string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
			`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ` +
			`ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ` +
			`ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/styles.xml" ` +
			`ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			`<Override PartName="/xl/sharedStrings.xml" ` +
			`ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" ` +
			`Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" ` +
			`Target="xl/workbook.xml"/></Relationships>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Target="sharedStrings.xml" ` +
			`Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings"/>` +
			`<Relationship Id="rId2" Target="styles.xml" ` +
			`Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles"/>` +
			`<Relationship Id="rId3" Target="worksheets/sheet1.xml" ` +
			`Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"/></Relationships>`},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<workbook ` + ns +
			` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<workbookPr date1904="false"/><bookViews><workbookView activeTab="0"/></bookViews>` +
			`<sheets><sheet name="download" r:id="rId3" sheetId="1"/></sheets></workbook>`},
		{"xl/sharedStrings.xml", `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<sst count="0" uniqueCount="0" ` + ns + `/>`},
		{"xl/styles.xml", `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<styleSheet ` + ns + `>` +
			`<numFmts count="2"><numFmt numFmtId="165" formatCode="yyyy-MM-dd"/>` +
			`<numFmt numFmtId="166" formatCode="yyyy-MM-dd hh:mm:ss"/></numFmts>` +
			`<fonts count="2"><font><sz val="11.0"/><color indexed="8"/><name val="Calibri"/><family val="2"/>` +
			`<scheme val="minor"/></font><font><name val="宋体"/><sz val="10.0"/></font></fonts>` +
			`<fills count="2"><fill><patternFill patternType="none"/></fill>` +
			`<fill><patternFill patternType="darkGray"/></fill></fills>` +
			`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
			`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
			`<cellXfs count="6"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
			`<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="true"/>` +
			`<xf numFmtId="165" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="true"/>` +
			`<xf numFmtId="166" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="true"/>` +
			`<xf numFmtId="49" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="true"/>` +
			`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="true"/>` +
			`</cellXfs></styleSheet>`},
		{"xl/worksheets/sheet1.xml", sheet.String()},
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, f := range files {
		w, err := z.Create(f.name)
		if err != nil {
			return nil, err
		}
		if _, err = w.Write([]byte(f.body)); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// ExportFilename validates the user's file name and adds the type's extension.
func ExportFilename(name, format string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", Reject(422, "file name 不能为空!")
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) || strings.ContainsRune(name, 0) || name == "." || name == ".." ||
		len([]rune(name)) > 200 {
		return "", Reject(422, "文件名无效")
	}
	return name + "." + format, nil
}
