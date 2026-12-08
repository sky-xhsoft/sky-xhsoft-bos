package jrxml

import (
	"encoding/json"
	"fmt"
	"html"
	"math/big"
	"reflect"
	"strings"
)

type block struct {
	name      string
	band      band
	env       environment
	final     *environment
	root      *environment
	startPage bool
}
type renderBudget struct{ rows, blocks, loads int }

func copyEnv(e environment) environment {
	v := map[string]any{}
	for k, x := range e.vars {
		v[k] = x
	}
	return environment{fields: e.fields, params: e.params, vars: v}
}
func condition(e expression, env environment) (bool, error) {
	if e == nil {
		return true, nil
	}
	v, err := e.eval(env)
	if err != nil {
		return false, err
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("printWhenExpression 必须返回布尔值")
	}
	return b, nil
}
func (r *Report) initial(v variable, env environment) (any, error) {
	if v.initial != nil {
		return v.initial.eval(env)
	}
	if v.calculation == "Sum" || v.calculation == "Count" {
		return json.Number("0"), nil
	}
	return nil, nil
}
func (r *Report) blocks(rows []map[string]any, params map[string]any, depth int, budget *renderBudget) ([]block, *environment, error) {
	budget.rows += len(rows)
	if depth > 4 || len(rows) > MaxRows || budget.rows > 500 {
		return nil, nil, fmt.Errorf("子报表深度最多4层，每表最多100行，总计最多500行")
	}
	for _, row := range rows {
		for _, f := range r.Fields {
			if _, ok := row[f]; !ok {
				return nil, nil, fmt.Errorf("模板字段 %s 未发布或无打印权限；不执行 SQL 别名/连接", f)
			}
		}
	}
	env := environment{fields: map[string]any{}, params: map[string]any{}, vars: map[string]any{"REPORT_COUNT": json.Number("0"), "PAGE_NUMBER": json.Number("1")}}
	if len(rows) > 0 {
		env.fields = rows[0]
	}
	for k, v := range params {
		env.params[k] = v
	}
	for _, p := range r.parameters {
		if _, ok := env.params[p.name]; !ok {
			var v any
			var err error
			if p.expr != nil {
				v, err = p.expr.eval(env)
				if err != nil {
					return nil, nil, err
				}
			}
			env.params[p.name] = v
		}
	}
	for _, p := range r.parameters {
		value := env.params[p.name]
		if value == nil {
			continue
		}
		kind, _ := parameterKind(p.class)
		if kind == "number" {
			n, ok := decimal(value)
			if !ok {
				return nil, nil, fmt.Errorf("参数 %s 必须为有限十进制数", p.name)
			}
			env.params[p.name] = decimalValue(n)
		}
		if kind == "boolean" {
			if _, ok := value.(bool); !ok {
				return nil, nil, fmt.Errorf("参数 %s 必须为布尔值", p.name)
			}
		}
	}
	for _, v := range r.variables {
		x, err := r.initial(v, env)
		if err != nil {
			return nil, nil, err
		}
		env.vars[v.name] = x
	}
	final := new(environment)
	out := []block{}
	add := func(name string, bands []band, start bool) error {
		for i, b := range bands {
			if len(b.elements) == 1 && b.elements[0].kind == "subreport" {
				ok, err := condition(b.when, env)
				if err != nil {
					return err
				}
				if !ok {
					continue
				}
				e := b.elements[0]
				ok, err = condition(e.when, env)
				if err != nil {
					return err
				}
				if !ok {
					continue
				}
				budget.loads++
				if budget.loads > 100 {
					return fmt.Errorf("子报表加载最多100次")
				}
				if r.LoadSubreport == nil {
					return fmt.Errorf("子报表必须通过已授权关联表加载")
				}
				ref, err := e.expr.eval(env)
				if err != nil {
					return err
				}
				p := map[string]any{}
				for k, v := range env.params {
					p[k] = v
				}
				for k, v := range e.subparams {
					p[k], err = v.eval(env)
					if err != nil {
						return err
					}
				}
				child, data, err := r.LoadSubreport(cell(ref), env.fields, p)
				if err != nil {
					return err
				}
				if child.Width-child.Left-child.Right > r.Width-r.Left-r.Right {
					return fmt.Errorf("子报表宽度超出父模板内容区")
				}
				children, _, err := child.blocks(data, p, depth+1, budget)
				if err != nil {
					return err
				}
				if len(children) > 0 && start && i == 0 {
					children[0].startPage = true
				}
				for j := range children {
					context := copyEnv(env)
					children[j].root = &context
				}
				out = append(out, children...)
			} else {
				out = append(out, block{name: name, band: b, env: copyEnv(env), final: final, startPage: start && i == 0})
				budget.blocks++
				if budget.blocks > 10000 {
					return fmt.Errorf("打印带区超过10000项")
				}
			}
		}
		return nil
	}
	if len(rows) == 0 {
		if err := add("noData", r.Bands["noData"], false); err != nil {
			return nil, nil, err
		}
		*final = copyEnv(env)
		return out, final, nil
	}
	if err := add("title", r.Bands["title"], false); err != nil {
		return nil, nil, err
	}
	// Child reports expand into the parent page stream; their headers/footers are emitted once.
	if depth > 0 {
		for _, n := range []string{"pageHeader", "columnHeader"} {
			if err := add(n, r.Bands[n], false); err != nil {
				return nil, nil, err
			}
		}
	}
	previous := make([]any, len(r.groups))
	for index, row := range rows {
		next := copyEnv(env)
		next.fields = row
		keys := make([]any, len(r.groups))
		changed := len(r.groups)
		for i, g := range r.groups {
			v, err := g.expr.eval(next)
			if err != nil {
				return nil, nil, err
			}
			keys[i] = v
			if changed == len(r.groups) && (index == 0 || !reflect.DeepEqual(previous[i], v)) {
				changed = i
			}
		}
		if index > 0 {
			for i := len(r.groups) - 1; i >= changed; i-- {
				if err := add("groupFooter:"+r.groups[i].name, r.groups[i].footer, false); err != nil {
					return nil, nil, err
				}
			}
		}
		env.fields = row
		for i := changed; i < len(r.groups); i++ {
			g := r.groups[i]
			env.vars[g.name+"_COUNT"] = json.Number("0")
			for _, v := range r.variables {
				if v.resetGroup == g.name {
					x, err := r.initial(v, env)
					if err != nil {
						return nil, nil, err
					}
					env.vars[v.name] = x
				}
			}
			if err := add("groupHeader:"+g.name, g.header, g.newPage && index > 0); err != nil {
				return nil, nil, err
			}
		}
		previous = keys
		for _, g := range r.groups {
			n, _ := decimal(env.vars[g.name+"_COUNT"])
			env.vars[g.name+"_COUNT"] = decimalValue(n.Add(n, big.NewRat(1, 1)))
		}
		env.vars["REPORT_COUNT"] = json.Number(fmt.Sprint(index + 1))
		for _, v := range r.variables {
			value, err := v.expr.eval(env)
			if err != nil {
				return nil, nil, err
			}
			if v.calculation == "Nothing" {
				env.vars[v.name] = value
				continue
			}
			if value == nil {
				continue
			}
			a, ok := decimal(env.vars[v.name])
			if !ok {
				return nil, nil, fmt.Errorf("变量 %s 初值不是数字", v.name)
			}
			b := big.NewRat(1, 1)
			if v.calculation == "Sum" {
				b, ok = decimal(value)
				if !ok {
					return nil, nil, fmt.Errorf("变量 %s 只能汇总数字", v.name)
				}
			}
			value, err = checkedDecimal(a.Add(a, b))
			if err != nil {
				return nil, nil, err
			}
			env.vars[v.name] = value
		}
		if err := add("detail", r.Bands["detail"], false); err != nil {
			return nil, nil, err
		}
	}
	for i := len(r.groups) - 1; i >= 0; i-- {
		if err := add("groupFooter:"+r.groups[i].name, r.groups[i].footer, false); err != nil {
			return nil, nil, err
		}
	}
	if err := add("summary", r.Bands["summary"], false); err != nil {
		return nil, nil, err
	}
	if depth > 0 {
		footer := "pageFooter"
		if len(r.Bands["lastPageFooter"]) > 0 {
			footer = "lastPageFooter"
		}
		for _, n := range []string{"columnFooter", footer} {
			if err := add(n, r.Bands[n], false); err != nil {
				return nil, nil, err
			}
		}
	}
	*final = copyEnv(env)
	return out, final, nil
}
func height(bs []band) int {
	n := 0
	for _, b := range bs {
		n += b.height
	}
	return n
}
func renderBlock(out *strings.Builder, b block, page, pages int) error {
	env := copyEnv(b.env)
	env.vars["PAGE_NUMBER"] = json.Number(fmt.Sprint(page))
	show, err := condition(b.band.when, env)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, `<section class="band" data-band="%s" style="height:%dpt">`, html.EscapeString(b.name), b.band.height)
	if show {
		for _, e := range b.band.elements {
			ok, err := condition(e.when, env)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			value := e.text
			if e.expr != nil {
				eval := env
				if e.evaluation == "Report" {
					eval = copyEnv(*b.final)
					eval.vars["PAGE_NUMBER"] = json.Number(fmt.Sprint(pages))
				}
				v, err := e.expr.eval(eval)
				if err != nil {
					return err
				}
				value, err = formatValue(v, e.pattern)
				if err != nil {
					return err
				}
			}
			border := ""
			if e.kind == "rectangle" {
				border = "border:1pt solid currentColor;"
			}
			if e.kind == "line" {
				if e.w == 0 {
					border = "border-left:1pt solid currentColor;"
				} else {
					border = "border-top:1pt solid currentColor;"
				}
			}
			vertical := map[string]string{"top": "flex-start", "middle": "center", "bottom": "flex-end"}[e.vertical]
			fmt.Fprintf(out, `<span class="text" style="left:%dpt;top:%dpt;width:%dpt;height:%dpt;font-size:%dpt;text-align:%s;`, e.x, e.y, e.w, e.h, e.size, e.align)
			fmt.Fprintf(out, `font-weight:%s;font-style:%s;color:%s;background:%s;justify-content:%s;%s"><span>`,
				e.bold, e.italic, e.color, e.background, vertical, border)
			out.WriteString(html.EscapeString(value))
			out.WriteString("</span></span>")
		}
	}
	out.WriteString("</section>")
	if out.Len() > 8<<20 {
		return fmt.Errorf("打印输出超过8 MiB，请减少记录")
	}
	return nil
}
func (r *Report) Render(rows []map[string]any, params map[string]any) (string, error) {
	if len(rows) == 0 || len(rows) > MaxRows {
		return "", fmt.Errorf("打印记录须为1–%d条", MaxRows)
	}
	return r.render(rows, params, &renderBudget{})
}
func (r *Report) render(rows []map[string]any, params map[string]any, budget *renderBudget) (string, error) {
	blocks, final, err := r.blocks(rows, params, 0, budget)
	if err != nil {
		return "", err
	}
	footerHeight := height(r.Bands["pageFooter"])
	if h := height(r.Bands["lastPageFooter"]); h > footerHeight {
		footerHeight = h
	}
	capacity := r.Height - r.Top - r.Bottom - height(r.Bands["pageHeader"]) - height(r.Bands["columnHeader"]) - height(r.Bands["columnFooter"]) - footerHeight
	if capacity <= 0 {
		return "", fmt.Errorf("页眉页脚超出页面高度")
	}
	pages := [][]block{{}}
	used := 0
	for _, b := range blocks {
		if b.band.height > capacity {
			return "", fmt.Errorf("带区 %s 超过单页可用高度 %d", b.name, capacity)
		}
		if len(pages[len(pages)-1]) > 0 && (b.startPage || used+b.band.height > capacity) {
			pages = append(pages, []block{})
			used = 0
		}
		pages[len(pages)-1] = append(pages[len(pages)-1], b)
		used += b.band.height
		if len(pages) > 500 {
			return "", fmt.Errorf("打印超过500页")
		}
	}
	var out strings.Builder
	out.WriteString(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">` +
		`<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'"><title>`)
	out.WriteString(html.EscapeString(r.Name))
	out.WriteString("</title><style>")
	fmt.Fprintf(&out, "@page{size:%dpt %dpt;margin:0}.page{width:%dpt;height:%dpt;padding:%dpt %dpt %dpt %dpt;}",
		r.Width, r.Height, r.Width, r.Height, r.Top, r.Right, r.Bottom, r.Left)
	out.WriteString("body{margin:0;font-family:Arial,sans-serif;color:#000}" +
		".page{box-sizing:border-box;display:flex;flex-direction:column;break-after:page;overflow:hidden}" +
		".page:last-child{break-after:auto}" +
		".band{position:relative;flex-shrink:0;break-inside:avoid}" +
		".text{position:absolute;display:flex;flex-direction:column;white-space:pre-wrap;overflow-wrap:anywhere;overflow:hidden;box-sizing:border-box}" +
		".page-foot{margin-top:auto}" +
		"aside{font:12px sans-serif;color:#555;margin:8px}" +
		"@media print{aside{display:none}}")
	out.WriteString("</style></head><body><aside>")
	for _, w := range r.Warnings {
		out.WriteString(html.EscapeString(w) + "<br>")
	}
	out.WriteString("</aside>")
	for i, items := range pages {
		fmt.Fprintf(&out, `<article class="page" data-page="%d">`, i+1)
		first, last := *final, *final
		if len(items) > 0 {
			first = items[0].env
			last = items[len(items)-1].env
			if items[0].root != nil {
				first = *items[0].root
			}
			if items[len(items)-1].root != nil {
				last = *items[len(items)-1].root
			}
		}
		render := func(name string, env environment) error {
			for _, b := range r.Bands[name] {
				if err := renderBlock(&out, block{name: name, band: b, env: env, final: final}, i+1, len(pages)); err != nil {
					return err
				}
			}
			return nil
		}
		for len(items) > 0 && items[0].name == "title" && items[0].final == final {
			if err := renderBlock(&out, items[0], i+1, len(pages)); err != nil {
				return "", err
			}
			items = items[1:]
		}
		for _, n := range []string{"pageHeader", "columnHeader"} {
			if err := render(n, first); err != nil {
				return "", err
			}
		}
		for _, b := range items {
			if err := renderBlock(&out, b, i+1, len(pages)); err != nil {
				return "", err
			}
		}
		out.WriteString(`<div class="page-foot">`)
		if err := render("columnFooter", last); err != nil {
			return "", err
		}
		footer := "pageFooter"
		if i == len(pages)-1 && len(r.Bands["lastPageFooter"]) > 0 {
			footer = "lastPageFooter"
		}
		if err := render(footer, last); err != nil {
			return "", err
		}
		out.WriteString("</div></article>")
	}
	out.WriteString("</body></html>")
	return out.String(), nil
}

// Object templates reset variables and objectid for each selected object.
func (r *Report) RenderObjects(rows []map[string]any, params map[string]any) (string, error) {
	if len(rows) == 0 || len(rows) > MaxRows {
		return "", fmt.Errorf("打印记录须为1–%d条", MaxRows)
	}
	var out strings.Builder
	budget := &renderBudget{}
	for i, row := range rows {
		p := map[string]any{}
		for k, v := range params {
			p[k] = v
		}
		p["objectid"] = row["id"]
		doc, err := r.render([]map[string]any{row}, p, budget)
		if err != nil {
			return "", err
		}
		head, body, _ := strings.Cut(doc, "<body>")
		body = strings.TrimSuffix(body, "</body></html>")
		if i == 0 {
			out.WriteString(head + "<body>")
		} else {
			out.WriteString(`<div style="break-before:page"></div>`)
		}
		out.WriteString(body)
		if out.Len() > 8<<20 {
			return "", fmt.Errorf("打印输出超过8 MiB，请减少记录")
		}
	}
	out.WriteString("</body></html>")
	return out.String(), nil
}
