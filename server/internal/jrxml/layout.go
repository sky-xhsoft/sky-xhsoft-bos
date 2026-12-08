package jrxml

import (
	"fmt"
	"strings"
)

func (r *Report) applyStyle(e *element, name string, seen map[string]bool) error {
	if name == "" {
		return nil
	}
	if seen[name] || len(seen) >= 8 {
		return fmt.Errorf("样式循环或继承过深")
	}
	seen[name] = true
	s := r.styles[name]
	if s == nil {
		return fmt.Errorf("样式不存在：%s", name)
	}
	if err := r.applyStyle(e, s.attrs["style"], seen); err != nil {
		return err
	}
	var err error
	e.size, err = s.integer("fontSize", e.size, 1, 200)
	if err != nil {
		return err
	}
	if v := s.attrs["hAlign"]; v != "" {
		e.align = strings.ToLower(v)
	}
	if v := s.attrs["vAlign"]; v != "" {
		e.vertical = strings.ToLower(v)
	}
	for _, p := range []struct {
		key  string
		dest *string
	}{{"forecolor", &e.color}, {"backcolor", &e.background}} {
		if v := s.attrs[p.key]; v != "" {
			*p.dest = v
		}
	}
	if v, ok := s.attrs["isBold"]; ok {
		e.bold = "normal"
		if v == "true" {
			e.bold = "bold"
		}
	}
	if v, ok := s.attrs["isItalic"]; ok {
		e.italic = "normal"
		if v == "true" {
			e.italic = "italic"
		}
	}
	if v := s.attrs["mode"]; v != "" {
		e.mode = v
	}
	return nil
}
func (r *Report) readBand(n *node) (band, error) {
	b := band{}
	var err error
	b.height, err = n.integer("height", 0, 0, 5000)
	if err != nil {
		return b, err
	}
	b.when, err = optionalExpr(n, "printWhenExpression")
	if err != nil {
		return b, err
	}
	for _, en := range n.children {
		if en.name == "printWhenExpression" {
			continue
		}
		e := element{kind: en.name, size: 10, align: "left", vertical: "top",
			bold: "normal", italic: "normal", color: "#000000", background: "#FFFFFF",
			mode: "Transparent"}
		e.evaluation = en.attr("evaluationTime", "Now")
		if !contains("Now Report", e.evaluation) {
			return b, fmt.Errorf("只支持 evaluationTime=Now/Report")
		}
		e.pattern = en.attrs["pattern"]
		if err = validatePattern(e.pattern); err != nil {
			return b, err
		}
		p := en.child("reportElement")
		if p == nil {
			return b, fmt.Errorf("缺少reportElement")
		}
		if p.attr("positionType", "FixRelativeToTop") != "FixRelativeToTop" {
			return b, fmt.Errorf("不支持动态定位positionType")
		}
		for _, s := range []struct {
			key  string
			dest *int
		}{{"x", &e.x}, {"y", &e.y}, {"width", &e.w}, {"height", &e.h}} {
			*s.dest, err = p.integer(s.key, 0, 0, 5000)
			if err != nil {
				return b, err
			}
		}
		if e.x+e.w > r.Width-r.Left-r.Right || e.y+e.h > b.height {
			return b, fmt.Errorf("元素超出带区/页面边界")
		}
		if err = r.applyStyle(&e, p.attr("style", r.defaultStyle), map[string]bool{}); err != nil {
			return b, err
		}
		for _, s := range []struct {
			key  string
			dest *string
		}{{"forecolor", &e.color}, {"backcolor", &e.background}} {
			if v := p.attrs[s.key]; v != "" {
				*s.dest = v
			}
		}
		e.when, err = optionalExpr(p, "printWhenExpression")
		if err != nil {
			return b, err
		}
		if t := en.child("textElement"); t != nil {
			e.align = strings.ToLower(t.attr("textAlignment", e.align))
			e.vertical = strings.ToLower(t.attr("verticalAlignment", e.vertical))
			if f := t.child("font"); f != nil {
				e.size, err = f.integer("size", e.size, 1, 200)
				if err != nil {
					return b, err
				}
				if v, ok := f.attrs["isBold"]; ok {
					e.bold = "normal"
					if v == "true" {
						e.bold = "bold"
					}
				}
				if v, ok := f.attrs["isItalic"]; ok {
					e.italic = "normal"
					if v == "true" {
						e.italic = "italic"
					}
				}
			}
		}
		if !contains("left center right justified", e.align) || !contains("top middle bottom", e.vertical) {
			return b, fmt.Errorf("对齐无效")
		}
		if e.align == "justified" {
			e.align = "justify"
		}
		e.mode = p.attr("mode", e.mode)
		if e.mode != "Transparent" && e.mode != "Opaque" {
			return b, fmt.Errorf("mode 只支持 Transparent/Opaque")
		}
		if e.mode == "Transparent" {
			e.background = "transparent"
		}
		if !color.MatchString(e.color) || (e.background != "transparent" && !color.MatchString(e.background)) {
			return b, fmt.Errorf("颜色无效")
		}
		switch en.name {
		case "staticText":
			if t := en.child("text"); t != nil {
				e.text = t.text
			}
		case "textField":
			e.expr, err = requiredExpr(en, "textFieldExpression")
		case "subreport":
			e.expr, err = requiredExpr(en, "subreportExpression")
			e.subparams = map[string]expression{}
			for _, p := range en.children {
				if p.name == "subreportParameter" {
					name := p.attrs["name"]
					if !identifier.MatchString(name) || e.subparams[name] != nil {
						return b, fmt.Errorf("子报表参数无效或重复")
					}
					value, er := requiredExpr(p, "subreportParameterExpression")
					if er != nil {
						return b, er
					}
					e.subparams[name] = value
				}
			}
			count := 0
			for _, c := range n.children {
				if c.name != "printWhenExpression" {
					count++
				}
			}
			if e.x != 0 || e.y != 0 || count != 1 {
				return b, fmt.Errorf("子报表必须独占带区，x/y为0；按内容高度受控展开")
			}
		case "line", "rectangle":
			if en.name == "line" && e.w != 0 && e.h != 0 {
				return b, fmt.Errorf("line仅支持水平或垂直线")
			}
			if g := en.child("graphicElement"); g != nil {
				if pen := g.child("pen"); pen != nil {
					if pen.attr("lineWidth", "1") != "1" || pen.attr("lineStyle", "Solid") != "Solid" {
						return b, fmt.Errorf("绘图仅支持1pt实线")
					}
					if v := pen.attrs["lineColor"]; v != "" {
						if !color.MatchString(v) {
							return b, fmt.Errorf("线颜色无效")
						}
						e.color = v
					}
				}
			}
		}
		if err != nil {
			return b, err
		}
		b.elements = append(b.elements, e)
	}
	return b, nil
}
