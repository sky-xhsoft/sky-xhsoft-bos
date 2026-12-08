// Package bc interprets a bounded JRXML subset without executing SQL, Java or external resources.
package jrxml

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const MaxBytes = 1 << 20
const MaxRows = 100

type node struct {
	name     string
	attrs    map[string]string
	text     string
	children []*node
}

func (n *node) child(name string) *node {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}
func (n *node) attr(key, fallback string) string {
	if v, ok := n.attrs[key]; ok {
		return v
	}
	return fallback
}
func (n *node) integer(key string, fallback, min, max int) (int, error) {
	raw, ok := n.attrs[key]
	if !ok {
		return fallback, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < min || v > max {
		return 0, fmt.Errorf("%s.%s 必须为 %d–%d 的整数", n.name, key, min, max)
	}
	return v, nil
}

type element struct {
	kind, text, pattern, evaluation, style, mode     string
	expr, when                                       expression
	subparams                                        map[string]expression
	x, y, w, h, size                                 int
	align, vertical, bold, italic, color, background string
}
type band struct {
	height   int
	elements []element
	when     expression
}
type parameter struct {
	name, class string
	expr        expression
	prompt      bool
}
type variable struct {
	name, calculation, resetGroup string
	expr, initial                 expression
}
type group struct {
	name           string
	expr           expression
	header, footer []band
	newPage        bool
}
type Report struct {
	Name                                    string
	Width, Height, Left, Right, Top, Bottom int
	Bands                                   map[string][]band
	Fields                                  []string
	parameters                              []parameter
	variables                               []variable
	groups                                  []group
	styles                                  map[string]*node
	defaultStyle                            string
	Warnings                                []string
	LoadSubreport                           SubreportLoader
}

// SubreportLoader must supply already-authorized rows. No SQL or external file access is performed by this package.
type SubreportLoader func(reference string, parent map[string]any, params map[string]any) (*Report, []map[string]any, error)

var children = map[string]string{
	"jasperReport": "property style parameter queryString field variable group title pageHeader columnHeader detail " +
		"columnFooter pageFooter lastPageFooter summary noData",
	"parameter": "parameterDescription defaultValueExpression", "field": "fieldDescription", "variable": "variableExpression initialValueExpression",
	"group": "groupExpression groupHeader groupFooter", "groupHeader": "band", "groupFooter": "band",
	"title": "band", "pageHeader": "band", "columnHeader": "band", "detail": "band", "columnFooter": "band", "pageFooter": "band",
	"lastPageFooter": "band", "summary": "band", "noData": "band",
	"band":       "printWhenExpression staticText textField subreport line rectangle",
	"staticText": "reportElement textElement text", "textField": "reportElement textElement textFieldExpression",
	"textElement": "font", "reportElement": "printWhenExpression",
	"subreport": "reportElement subreportExpression subreportParameter", "subreportParameter": "subreportParameterExpression",
	"line": "reportElement graphicElement", "rectangle": "reportElement graphicElement", "graphicElement": "pen",
}
var attributes = map[string]string{
	"jasperReport": "name language pageWidth pageHeight columnWidth leftMargin rightMargin topMargin bottomMargin orientation uuid whenNoDataType",
	"property":     "name value", "parameter": "name class isForPrompting", "field": "name class",
	"variable": "name class calculation resetType resetGroup", "queryString": "language",
	"group": "name isStartNewPage", "band": "height splitType", "textField": "isBlankWhenNull evaluationTime pattern",
	"reportElement": "x y width height uuid key forecolor backcolor mode style positionType",
	"textElement":   "textAlignment verticalAlignment", "font": "fontName size isBold isItalic pdfFontName pdfEncoding isPdfEmbedded",
	"style":               "name style isDefault fontName fontSize isBold isItalic forecolor backcolor hAlign vAlign mode",
	"textFieldExpression": "class", "subreportExpression": "class", "subreportParameter": "name",
	"pen": "lineWidth lineColor lineStyle",
}
var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var color = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func contains(list, value string) bool {
	for _, v := range strings.Fields(list) {
		if v == value {
			return true
		}
	}
	return false
}

func Parse(data []byte) (*Report, error) {
	if len(data) == 0 || len(data) > MaxBytes || !utf8.Valid(data) {
		return nil, fmt.Errorf("请上传不超过1 MiB的 UTF-8 JRXML")
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var root *node
	stack := []*node{}
	count := 0
	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("JRXML XML 无效：%w", err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return nil, fmt.Errorf("不支持 DTD/实体声明；请移除 DOCTYPE 后上传")
		case xml.StartElement:
			count++
			if count > 20000 || len(stack) >= 24 {
				return nil, fmt.Errorf("JRXML 结构超过限制")
			}
			n := &node{name: t.Name.Local, attrs: map[string]string{}}
			if len(stack) == 0 {
				if root != nil || n.name != "jasperReport" {
					return nil, fmt.Errorf("根元素必须为 jasperReport")
				}
				root = n
			} else {
				p := stack[len(stack)-1]
				if !contains(children[p.name], n.name) {
					return nil, fmt.Errorf("暂不支持 JRXML 元素 %s/%s", p.name, n.name)
				}
				p.children = append(p.children, n)
			}
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" || (a.Name.Space == "http://www.w3.org/2001/XMLSchema-instance" && a.Name.Local == "schemaLocation") {
					continue
				}
				if !contains(attributes[n.name], a.Name.Local) {
					return nil, fmt.Errorf("暂不支持 JRXML 属性 %s.%s", n.name, a.Name.Local)
				}
				if _, ok := n.attrs[a.Name.Local]; ok {
					return nil, fmt.Errorf("重复属性")
				}
				n.attrs[a.Name.Local] = a.Value
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(t)
			} else if strings.TrimSpace(string(t)) != "" {
				return nil, fmt.Errorf("根元素外存在文本")
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("JRXML 为空")
	}
	return build(root)
}
func build(root *node) (*Report, error) {
	if root.attr("language", "java") != "java" {
		return nil, fmt.Errorf("仅支持 Java 风格的受控表达式子集")
	}
	r := &Report{Name: root.attr("name", "打印"), Bands: map[string][]band{}, styles: map[string]*node{}, Warnings: []string{
		"受控 HTML 打印：固定带区分页，页眉页脚按页重复；浏览器字体度量与 Jasper 不完全相同。仅打印已保存的数据。",
	}}
	for _, s := range []struct {
		key                string
		dest               *int
		fallback, min, max int
	}{
		{"pageWidth", &r.Width, 595, 100, 3000}, {"pageHeight", &r.Height, 842, 100, 5000},
		{"leftMargin", &r.Left, 20, 0, 1000}, {"rightMargin", &r.Right, 20, 0, 1000}, {"topMargin", &r.Top, 20, 0, 1000}, {"bottomMargin", &r.Bottom, 20, 0, 1000},
	} {
		v, err := root.integer(s.key, s.fallback, s.min, s.max)
		if err != nil {
			return nil, err
		}
		*s.dest = v
	}
	if r.Left+r.Right >= r.Width || r.Top+r.Bottom >= r.Height {
		return nil, fmt.Errorf("页边距超出纸张")
	}
	for _, n := range root.children {
		if n.name == "style" {
			name := n.attrs["name"]
			if !identifier.MatchString(name) || r.styles[name] != nil {
				return nil, fmt.Errorf("样式名称无效或重复")
			}
			r.styles[name] = n
			if n.attrs["isDefault"] == "true" {
				if r.defaultStyle != "" {
					return nil, fmt.Errorf("只能有一个默认样式")
				}
				r.defaultStyle = name
			}
		}
	}
	names := map[string]bool{}
	for _, n := range root.children {
		switch n.name {
		case "queryString":
			r.Warnings = append(r.Warnings, "模板 queryString 不执行；数据仅来自所属表及授权关联明细，原 SQL 连接/过滤/排序不生效。")
		case "property", "style":
		case "parameter", "field", "variable", "group":
			name := n.attrs["name"]
			key := n.name + ":" + name
			if !identifier.MatchString(name) || names[key] {
				return nil, fmt.Errorf("参数、字段、变量、分组名称无效或重复：%s", name)
			}
			names[key] = true
			switch n.name {
			case "field":
				r.Fields = append(r.Fields, strings.ToLower(name))
			case "parameter":
				if _, err := parameterKind(n.attr("class", "java.lang.String")); err != nil {
					return nil, err
				}
				e, err := optionalExpr(n, "defaultValueExpression")
				if err != nil {
					return nil, err
				}
				r.parameters = append(r.parameters, parameter{name: name, class: n.attr("class",
					"java.lang.String"), expr: e, prompt: n.attr("isForPrompting", "true") != "false"})
			case "variable":
				reset := n.attr("resetType", "Report")
				if reset != "Report" && reset != "Group" {
					return nil, fmt.Errorf("变量只支持 Report/Group 重置")
				}
				calc := n.attr("calculation", "Nothing")
				if !contains("Sum Count Nothing", calc) {
					return nil, fmt.Errorf("不支持变量计算 %s", calc)
				}
				if name == "REPORT_COUNT" || name == "PAGE_NUMBER" {
					return nil, fmt.Errorf("不能覆盖内置变量")
				}
				e, err := requiredExpr(n, "variableExpression")
				if err != nil {
					return nil, err
				}
				initial, err := optionalExpr(n, "initialValueExpression")
				if err != nil {
					return nil, err
				}
				v := variable{name: name, calculation: calc, expr: e, initial: initial}
				if reset == "Group" {
					v.resetGroup = n.attrs["resetGroup"]
					if v.resetGroup == "" {
						return nil, fmt.Errorf("组变量缺少resetGroup")
					}
				}
				r.variables = append(r.variables, v)
			case "group":
				e, err := requiredExpr(n, "groupExpression")
				if err != nil {
					return nil, err
				}
				h, err := r.readBands(n.child("groupHeader"))
				if err != nil {
					return nil, err
				}
				f, err := r.readBands(n.child("groupFooter"))
				if err != nil {
					return nil, err
				}
				r.groups = append(r.groups, group{name: name, expr: e, header: h, footer: f, newPage: n.attrs["isStartNewPage"] == "true"})
			}
		default:
			if _, exists := r.Bands[n.name]; exists {
				return nil, fmt.Errorf("带区重复：%s", n.name)
			}
			bands, err := r.readBands(n)
			if err != nil {
				return nil, err
			}
			if contains("pageHeader columnHeader columnFooter pageFooter lastPageFooter", n.name) {
				for _, b := range bands {
					for _, e := range b.elements {
						if e.kind == "subreport" {
							return nil, fmt.Errorf("子报表不支持重复页眉页脚带区")
						}
					}
				}
			}
			r.Bands[n.name] = bands
		}
	}
	for _, g := range r.groups {
		if names["variable:"+g.name+"_COUNT"] {
			return nil, fmt.Errorf("不能覆盖分组计数变量")
		}
	}
	if len(r.groups) > 8 {
		return nil, fmt.Errorf("最多8层分组")
	}
	for _, v := range r.variables {
		if v.resetGroup != "" && !names["group:"+v.resetGroup] {
			return nil, fmt.Errorf("变量的分组不存在")
		}
	}
	return r, nil
}
func optionalExpr(n *node, name string) (expression, error) {
	if x := n.child(name); x != nil {
		return compile(x.text)
	}
	return nil, nil
}
func requiredExpr(n *node, name string) (expression, error) {
	e, err := optionalExpr(n, name)
	if e == nil && err == nil {
		err = fmt.Errorf("%s缺少%s", n.name, name)
	}
	return e, err
}
func (r *Report) readBands(n *node) ([]band, error) {
	bands := []band{}
	if n == nil {
		return bands, nil
	}
	for _, bn := range n.children {
		b, err := r.readBand(bn)
		if err != nil {
			return nil, err
		}
		bands = append(bands, b)
	}
	return bands, nil
}
