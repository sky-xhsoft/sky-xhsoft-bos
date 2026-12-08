package app

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// RawToken preserves prefixes so undefined prefixes can be rejected too. No DTD/entities.
func xmlDisplayError(value string) error {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	d := xml.NewDecoder(strings.NewReader(value))
	var stack []xml.Name
	spaces := []map[string]string{{"xml": "http://www.w3.org/XML/1998/namespace"}}
	roots := 0
	bad := func(message string) error {
		line, col := d.InputPos()
		return fmt.Errorf("不是有效的 XML：第%d行第%d列，%s", line, col, message)
	}
	for {
		token, err := d.RawToken()
		if err == io.EOF {
			if len(stack) != 0 || roots != 1 {
				return bad("需要一个完整根元素")
			}
			return nil
		}
		if err != nil {
			return bad(err.Error())
		}
		switch t := token.(type) {
		case xml.Directive:
			return bad("不支持DTD或实体声明")
		case xml.ProcInst:
			if strings.EqualFold(t.Target, "xml") && (t.Target != "xml" || roots != 0 || d.InputOffset() != int64(len(t.Inst)+len(t.Target)+5)) {
				return bad("XML声明必须位于文档开头")
			}
		case xml.StartElement:
			if len(stack) == 0 {
				roots++
				if roots > 1 {
					return bad("只能有一个根元素")
				}
			}
			ns := map[string]string{}
			for k, v := range spaces[len(spaces)-1] {
				ns[k] = v
			}
			attrs := map[xml.Name]bool{}
			for _, a := range t.Attr {
				if attrs[a.Name] {
					return bad("属性重复")
				}
				attrs[a.Name] = true
				if a.Name.Space == "xmlns" {
					if a.Name.Local == "xmlns" || a.Value == "" || (a.Name.Local == "xml" && a.Value != ns["xml"]) ||
						(a.Name.Local != "xml" && a.Value == ns["xml"]) || a.Value == "http://www.w3.org/2000/xmlns/" {
						return bad("命名空间声明无效")
					}
					ns[a.Name.Local] = a.Value
				} else if a.Name.Space == "" && a.Name.Local == "xmlns" {
					ns[""] = a.Value
				}
			}
			if t.Name.Space == "xmlns" || (t.Name.Space != "" && ns[t.Name.Space] == "") {
				return bad("未声明的命名空间前缀")
			}
			expanded := map[xml.Name]bool{}
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
					continue
				}
				name := a.Name
				if name.Space != "" {
					if ns[name.Space] == "" {
						return bad("未声明的属性前缀")
					}
					name.Space = ns[name.Space]
				}
				if expanded[name] {
					return bad("属性重复")
				}
				expanded[name] = true
			}
			stack = append(stack, t.Name)
			spaces = append(spaces, ns)
		case xml.EndElement:
			if len(stack) == 0 || stack[len(stack)-1] != t.Name {
				return bad("结束标签不匹配")
			}
			stack = stack[:len(stack)-1]
			spaces = spaces[:len(spaces)-1]
		case xml.CharData:
			if len(stack) == 0 && strings.TrimSpace(string(t)) != "" {
				return bad("根元素外不能有文本")
			}
		}
	}
}
