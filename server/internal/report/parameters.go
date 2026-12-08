package report

import (
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
)

var parameterName = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_]{0,79}$`)

type Parameter struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"paratype"`
	Default     string `json:"defaultvalue"`
	ColumnID    int64  `json:"sys_column_id"`
	Selection   string `json:"selectiontype"`
	Nullable    string `json:"nullable"`
}

// RecognizeParameters reads declarations only: no JRXML compilation, expressions,
// external entities, images, subreports, URLs or server paths are evaluated.
func RecognizeParameters(raw string) ([]Parameter, error) {
	if len(raw) > 256<<10 {
		return nil, fmt.Errorf("参数声明文件超过256KB")
	}
	d := xml.NewDecoder(strings.NewReader(raw))
	out := []Parameter{}
	seen := map[string]bool{}
	depth := 0
	rootSeen := false
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("XML声明无效")
		}
		switch n := t.(type) {
		case xml.Directive:
			return nil, fmt.Errorf("不允许DOCTYPE或实体声明")
		case xml.StartElement:
			depth++
			if depth > 32 {
				return nil, fmt.Errorf("XML嵌套过深")
			}
			if depth == 1 && rootSeen {
				return nil, fmt.Errorf("只能提供一个JRXML根节点")
			}
			if depth == 1 {
				rootSeen = true
			}
			if depth == 1 && n.Name.Local != "jasperReport" {
				return nil, fmt.Errorf("请选择JRXML参数声明")
			}
			if depth != 2 || n.Name.Local != "parameter" {
				continue
			}
			attrs := map[string]string{}
			for _, a := range n.Attr {
				attrs[a.Name.Local] = a.Value
			}
			name := attrs["name"]
			if attrs["isForPrompting"] == "false" || strings.HasPrefix(name, "REPORT_") {
				continue
			}
			if !parameterName.MatchString(name) {
				return nil, fmt.Errorf("参数名无效")
			}
			if seen[strings.ToUpper(name)] {
				return nil, fmt.Errorf("参数名重复：%s", name)
			}
			seen[strings.ToUpper(name)] = true
			kind := ""
			switch attrs["class"] {
			case "java.lang.String":
				kind = "S"
			case "java.util.Date", "java.sql.Date", "java.sql.Timestamp":
				kind = "D"
			case "java.lang.Integer", "java.lang.Long", "java.lang.Float", "java.lang.Double", "java.math.BigDecimal", "java.lang.Short":
				kind = "N"
			default:
				return nil, fmt.Errorf("未迁移的参数类型：%s", attrs["class"])
			}
			out = append(out, Parameter{Name: name, Description: name, Type: kind, Nullable: "Y", Selection: "S"})
			if len(out) > 64 {
				return nil, fmt.Errorf("参数最多64项")
			}
		case xml.EndElement:
			depth--
		}
	}
	if depth != 0 || !rootSeen {
		return nil, fmt.Errorf("XML声明不完整")
	}
	return out, nil
}
