package listops

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The original import page allowed files up to 20MB.
const MaxUploadBytes = 20 << 20
const MaxWorkbookBytes = 100 << 20
const MaxImportRows = 5000

type Sheet struct {
	Name        string
	Rows        [][]string
	LineNumbers []int
}

func CSV(records [][]string, separator rune) ([]byte, error) {
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	w.Comma = separator
	if err := w.WriteAll(records); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
func CellText(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}
func protectFormula(value string) string {
	trim := strings.TrimLeft(value, " \t\r\n")
	if len(trim) > 0 && strings.ContainsRune("=+-@", rune(trim[0])) {
		return "'" + value
	}
	return value
}
func ExcelColumn(n int) string {
	out := ""
	for n >= 0 {
		out = string(rune('A'+n%26)) + out
		n = n/26 - 1
	}
	return out
}
func cellIndex(name string) int {
	n := 0
	for _, ch := range name {
		if ch < 'A' || ch > 'Z' {
			break
		}
		n = n*26 + int(ch-'A'+1)
	}
	return n - 1
}
func xmlText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
func XLSX(records [][]string) ([]byte, error) {
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	files := map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels"
 ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml"
 ContentType="application/xml"/>
<Override PartName="/xl/workbook.xml"
 ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/worksheets/sheet1.xml"
 ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
</Types>`,
		"_rels/.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1"
 Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`,
		"xl/workbook.xml": `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<sheets>
<sheet name="数据" sheetId="1" r:id="rId1"/>
</sheets>
</workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1"
 Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
</Relationships>`,
	}
	var sheet strings.Builder
	sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<sheetData>`)
	for rowIndex, row := range records {
		fmt.Fprintf(&sheet, `<row r="%d">`, rowIndex+1)
		for col, value := range row {
			fmt.Fprintf(&sheet, `<c r="%s%d" t="inlineStr">
<is>
<t xml:space="preserve">%s</t>
</is>
</c>`, ExcelColumn(col), rowIndex+1, xmlText(value))
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData>
</worksheet>`)
	files["xl/worksheets/sheet1.xml"] = sheet.String()
	// Fixed archive order makes files deterministic; inline strings preserve decimal precision and leading zeroes.
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/worksheets/sheet1.xml"} {
		w, err := z.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err = w.Write([]byte(files[name])); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}
func ParseFile(filename string, content []byte, delimiter rune) (Sheet, error) {
	if len(content) > MaxUploadBytes {
		return Sheet{}, Reject(413, "文件超过20MB上限")
	}
	if strings.HasSuffix(strings.ToLower(filename), ".xlsx") {
		return parseXLSX(content)
	}
	if strings.HasSuffix(strings.ToLower(filename), ".xls") {
		return parseXLS(content)
	}
	if !strings.HasSuffix(strings.ToLower(filename), ".csv") && !strings.HasSuffix(strings.ToLower(filename), ".txt") {
		return Sheet{}, Reject(422, "请选择XLS、XLSX、CSV或TXT文件")
	}
	content = bytes.TrimPrefix(content, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(content) {
		return Sheet{}, Reject(422, "请使用UTF-8编码的文本文件")
	}
	reader := csv.NewReader(bytes.NewReader(content))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	rows := [][]string{}
	lines := []int{}
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Sheet{}, Reject(422, "文本格式无效：请检查引号与分隔符")
		}
		rows = append(rows, row)
		line, _ := reader.FieldPos(0)
		lines = append(lines, line)
		if len(rows) > MaxImportRows+100 {
			return Sheet{}, Reject(413, "文件行数超过5000条数据上限")
		}
	}
	return Sheet{Name: "文本", Rows: rows, LineNumbers: lines}, nil
}
func parseXLSX(content []byte) (Sheet, error) {
	z, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return Sheet{}, Reject(422, "XLSX文件无效")
	}
	files := map[string][]byte{}
	total := 0
	for _, f := range z.File {
		if f.UncompressedSize64 > MaxWorkbookBytes {
			return Sheet{}, Reject(413, "工作簿解压内容超限")
		}
		total += int(f.UncompressedSize64)
		if total > MaxWorkbookBytes {
			return Sheet{}, Reject(413, "工作簿解压内容超限")
		}
		if strings.HasSuffix(strings.ToLower(f.Name), "vbaproject.bin") {
			return Sheet{}, Reject(422, "不支持包含宏的工作簿")
		}
		reader, err := f.Open()
		if err != nil {
			return Sheet{}, err
		}
		raw, err := io.ReadAll(io.LimitReader(reader, MaxWorkbookBytes+1))
		reader.Close()
		if err != nil {
			return Sheet{}, err
		}
		if len(raw) > MaxWorkbookBytes {
			return Sheet{}, Reject(413, "工作簿内容超限")
		}
		files[f.Name] = raw
	}
	var book struct {
		Pr struct {
			Date1904 string `xml:"date1904,attr"`
		} `xml:"workbookPr"`
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if xml.Unmarshal(files["xl/workbook.xml"], &book) != nil || len(book.Sheets) == 0 {
		return Sheet{}, Reject(422, "工作簿没有可读取的工作表")
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
			Mode   string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	if xml.Unmarshal(files["xl/_rels/workbook.xml.rels"], &rels) != nil {
		return Sheet{}, Reject(422, "工作簿关系无效")
	}
	target := ""
	for _, rel := range rels.Items {
		if rel.ID == book.Sheets[0].RID && rel.Mode != "External" {
			if strings.HasPrefix(rel.Target, "/") {
				target = strings.TrimPrefix(path.Clean(rel.Target), "/")
			} else {
				target = path.Clean(path.Join("xl", rel.Target))
			}
		}
	}
	if !strings.HasPrefix(target, "xl/worksheets/") {
		return Sheet{}, Reject(422, "首工作表位置无效")
	}
	type richText struct {
		Text string `xml:"t"`
		Runs []struct {
			Text string `xml:"t"`
		} `xml:"r"`
	}
	text := func(r richText) string {
		value := r.Text
		for _, run := range r.Runs {
			value += run.Text
		}
		return value
	}
	var shared struct {
		Items []richText `xml:"si"`
	}
	if raw := files["xl/sharedStrings.xml"]; len(raw) > 0 {
		if err = xml.Unmarshal(raw, &shared); err != nil {
			return Sheet{}, Reject(422, "共享字符串无效")
		}
	}
	// Date-formatted numbers become dates, as the original import read date cells.
	var styles struct {
		NumFmts []struct {
			ID   int    `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmts>numFmt"`
		CellXfs []struct {
			NumFmt int `xml:"numFmtId,attr"`
		} `xml:"cellXfs>xf"`
	}
	if raw := files["xl/styles.xml"]; len(raw) > 0 {
		if err = xml.Unmarshal(raw, &styles); err != nil {
			return Sheet{}, Reject(422, "工作簿样式无效")
		}
	}
	codes := map[int]string{}
	for _, f := range styles.NumFmts {
		codes[f.ID] = f.Code
	}
	date1904 := book.Pr.Date1904 == "1" || book.Pr.Date1904 == "true"
	var sheet struct {
		Rows []struct {
			Index int `xml:"r,attr"`
			Cells []struct {
				Ref    string   `xml:"r,attr"`
				Type   string   `xml:"t,attr"`
				Style  int      `xml:"s,attr"`
				Value  string   `xml:"v"`
				Inline richText `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err = xml.Unmarshal(files[target], &sheet); err != nil {
		return Sheet{}, Reject(422, "工作表内容无效")
	}
	rows := [][]string{}
	for _, row := range sheet.Rows {
		index := row.Index
		if index == 0 {
			index = len(rows) + 1
		}
		if index > MaxImportRows+100 {
			return Sheet{}, Reject(413, "工作表行数超限")
		}
		for len(rows) < index {
			rows = append(rows, []string{})
		}
		values := []string{}
		for i, cell := range row.Cells {
			col := cellIndex(cell.Ref)
			if col < 0 {
				col = i
			}
			if col > 2000 {
				return Sheet{}, Reject(413, "工作表列数超限")
			}
			for len(values) <= col {
				values = append(values, "")
			}
			value := cell.Value
			switch cell.Type {
			case "inlineStr":
				value = text(cell.Inline)
			case "s":
				n, err := strconv.Atoi(value)
				if err != nil || n < 0 || n >= len(shared.Items) {
					return Sheet{}, Reject(422, "字符串索引无效")
				}
				value = text(shared.Items[n])
			case "e":
				return Sheet{}, Reject(422, fmt.Sprintf("工作表第%d行存在错误单元格", index))
			case "", "n":
				if cell.Style >= 0 && cell.Style < len(styles.CellXfs) && value != "" {
					id := styles.CellXfs[cell.Style].NumFmt
					if isDate, withTime := ExcelDateFormat(id, codes[id]); isDate {
						if serial, err := strconv.ParseFloat(value, 64); err == nil {
							value = ExcelSerialText(serial, date1904, withTime)
						}
					}
				}
			}
			values[col] = value
		}
		rows[index-1] = values
	}
	return Sheet{Name: book.Sheets[0].Name, Rows: rows}, nil
}
