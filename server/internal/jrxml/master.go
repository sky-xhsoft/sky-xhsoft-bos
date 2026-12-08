package jrxml

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"
)

type MasterField struct{ Name, Label string }
type MasterContext struct {
	Name, Description, Company, Type string
	Fields                           []MasterField
}

func xmlText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

var masterToken = regexp.MustCompile(`@[A-Za-z_]+`)

// ExpandMaster implements only the original text-generation markers. SQL placeholders become empty.
func ExpandMaster(raw []byte, c MasterContext) ([]byte, error) {
	if strings.Contains(string(raw), "<!--relate_tables-->") || strings.Contains(string(raw), "<!--subreport_sql_param-->") {
		return nil, fmt.Errorf("不支持主模板自动关联 SQL 标记；请显式配置引用 S 模板的受控 subreport")
	}
	if len(raw) > MaxBytes {
		return nil, fmt.Errorf("主模板超过1 MiB")
	}
	if len(c.Fields) > 60 {
		return nil, fmt.Errorf("主模板最多生成60个授权打印字段，请改用手工模板选择字段")
	}
	var fields, headers, details, object strings.Builder
	width := 500
	n := len(c.Fields)
	if n == 0 {
		return nil, fmt.Errorf("所属表没有可打印字段")
	}
	col := width / n
	if col < 8 {
		col = 8
	}
	for i, f := range c.Fields {
		if !identifier.MatchString(f.Name) {
			return nil, fmt.Errorf("字段名称无效")
		}
		fmt.Fprintf(&fields, `<field name="%s" class="java.lang.String"/>`, f.Name)
		static := func(x, y, w int, label string) string {
			return fmt.Sprintf(`<staticText><reportElement x="%d" y="%d" width="%d" height="20"/><text>%s</text></staticText>`, x, y, w, xmlText(label))
		}
		text := func(x, y, w int) string {
			return fmt.Sprintf(`<textField><reportElement x="%d" y="%d" width="%d" height="20"/><textFieldExpression>$F{%s}</textFieldExpression></textField>`,
				x, y, w, f.Name)
		}
		headers.WriteString(static(i*col, 0, col, f.Label))
		details.WriteString(text(i*col, 0, col))
		object.WriteString(static(0, i*22, 150, f.Label))
		object.WriteString(text(150, i*22, 350))
	}
	replacements := []string{
		"<!--fields-->", fields.String(), "<!--column_headers-->", headers.String(), "<!--text_fields-->", details.String(),
		"<!--object_detail-->", object.String(), "<!--relate_tables-->", "", "<!--subreport_sql_param-->", "",
		"@TableDescription", xmlText(c.Description), "@Company", xmlText(c.Company), "@report_name", xmlText(c.Name),
		"@title_band_height", fmt.Sprint(n * 22), "@detail_band_height", "0", "@sql_main", "", "@sql", "",
	}
	result := strings.NewReplacer(replacements...).Replace(string(raw))
	if token := masterToken.FindString(result); token != "" {
		return nil, fmt.Errorf("不支持主模板标记 %s", token)
	}
	if _, err := Parse([]byte(result)); err != nil {
		return nil, err
	}
	return []byte(result), nil
}
