package managedaction

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/dop251/goja"
	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"

	"xh-sky/server/internal/security"
)

// MaxUIScript bounds the text of a ui action script.
const MaxUIScript = 20000

// UIScriptAPI lists the members of the ui object the browser sandbox offers.
var UIScriptAPI = map[string]bool{"effect": true, "openObject": true, "openList": true, "confirm": true, "message": true,
	"refresh": true, "close": true}

// Effects are the statically declared calls that must all be authorized before execution.
type UIScript struct{ Effects []string }

var uiScripts = struct {
	sync.Mutex
	entries map[string]UIScript
}{entries: make(map[string]UIScript)}

func ParseUIScript(src string) (UIScript, error) {
	uiScripts.Lock()
	defer uiScripts.Unlock()
	if s, ok := uiScripts.entries[src]; ok {
		return s, nil
	}
	script, err := parseUIScript(src)
	if err == nil {
		if len(uiScripts.entries) >= 256 {
			clear(uiScripts.entries)
		}
		uiScripts.entries[src] = script
	}
	return script, err
}

func parseUIScript(src string) (UIScript, error) {
	if len(src) > MaxUIScript {
		return UIScript{}, fmt.Errorf("界面脚本超过 %d 字节", MaxUIScript)
	}
	if strings.TrimSpace(src) == "" {
		return UIScript{}, fmt.Errorf("界面脚本为空")
	}
	// The browser runs the script as the body of an async function, so await
	// and return are allowed. The wrapper shares the first line, keeping the
	// script's line numbers.
	program, err := parser.ParseFile(nil, "", uiScriptPrefix+src+uiScriptSuffix, 0, parser.WithDisableSourceMaps)
	if err != nil {
		return UIScript{}, fmt.Errorf("界面脚本语法错误：%s", uiScriptError(err, src))
	}
	// Text that closes the wrapper early is not a function body.
	if len(program.Body) != 1 {
		return UIScript{}, fmt.Errorf("界面脚本语法错误：脚本须为完整的函数体")
	}
	stmt, ok := program.Body[0].(*ast.ExpressionStatement)
	if !ok {
		return UIScript{}, fmt.Errorf("界面脚本语法错误：脚本须为完整的函数体")
	}
	fn, ok := stmt.Expression.(*ast.FunctionLiteral)
	if !ok || int(fn.Body.RightBrace) != program.File.Base()+len(uiScriptPrefix+src+"\n") {
		return UIScript{}, fmt.Errorf("界面脚本语法错误：脚本须为完整的函数体")
	}
	if _, err := goja.CompileAST(program, false); err != nil {
		return UIScript{}, fmt.Errorf("界面脚本语法错误：%w", err)
	}
	position := func(idx int) string {
		p := program.File.Position(idx - program.File.Base())
		if p.Line == 1 {
			p.Column -= len(uiScriptPrefix)
		}
		return fmt.Sprintf("第 %d 行第 %d 列", p.Line, p.Column)
	}
	var result UIScript
	var issue error
	direct := map[*ast.Identifier]bool{}
	walkAST(reflect.ValueOf(fn.Body), func(node any) {
		if issue != nil {
			return
		}
		if id, ok := node.(*ast.Identifier); ok && id.Name.String() == "ui" && !direct[id] {
			issue = fmt.Errorf("%s：ui 须直接调用已登记的方法", position(int(id.Idx)))
			return
		}
		call, ok := node.(*ast.CallExpression)
		if !ok {
			return
		}
		dot, ok := call.Callee.(*ast.DotExpression)
		if !ok || issue != nil {
			return
		}
		object, ok := dot.Left.(*ast.Identifier)
		if !ok || object.Name.String() != "ui" {
			return
		}
		direct[object] = true
		member := dot.Identifier.Name.String()
		at := position(int(dot.Identifier.Idx))
		if !UIScriptAPI[member] {
			issue = fmt.Errorf("%s：界面脚本不支持 ui.%s", at, member)
			return
		}
		if member != "effect" {
			return
		}
		var key *ast.StringLiteral
		if len(call.ArgumentList) > 0 {
			key, _ = call.ArgumentList[0].(*ast.StringLiteral)
		}
		if key == nil {
			issue = fmt.Errorf("%s：ui.effect 的效果键须为字符串常量", at)
			return
		}
		k := key.Value.String()
		if _, ok := uiEffects[k]; !ok {
			issue = fmt.Errorf("%s：界面效果 %q 未登记", at, k)
			return
		}
		if !slices.Contains(result.Effects, k) {
			result.Effects = append(result.Effects, k)
		}
	})
	return result, issue
}

const (
	uiScriptPrefix = "(async function (ui, context) {"
	uiScriptSuffix = "\n})"
)

// uiScriptError reports the first syntax error at its place in the script. An
// error found in the wrapper's closing line (the script ends too early) is
// reported at the end of the script's last line.
func uiScriptError(err error, src string) string {
	var list parser.ErrorList
	var one *parser.Error
	if errors.As(err, &list) && len(list) > 0 {
		one = list[0]
	} else if !errors.As(err, &one) {
		return err.Error()
	}
	if one.File == nil {
		return one.Message
	}
	p := one.File.Position(one.Offset)
	if p.Line == 1 {
		p.Column -= len(uiScriptPrefix)
	}
	if lines := strings.Split(src, "\n"); p.Line > len(lines) {
		p.Line = len(lines)
		p.Column = len(lines[len(lines)-1]) + 1
	}
	if p.Column < 1 {
		p.Column = 1
	}
	return fmt.Sprintf("第 %d 行第 %d 列 %s", p.Line, p.Column, one.Message)
}

// walkAST visits every call expression reachable from v. The goja AST has no
// visitor, so the walk follows its exported pointers, interfaces, slices and
// structs; the source file is skipped.
func walkAST(v reflect.Value, visit func(any)) {
	switch v.Kind() {
	case reflect.Interface:
		if !v.IsNil() {
			walkAST(v.Elem(), visit)
		}
	case reflect.Pointer:
		if v.IsNil() {
			return
		}
		visit(v.Interface())
		if v.Elem().Kind() == reflect.Struct {
			walkAST(v.Elem(), visit)
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			walkAST(v.Index(i), visit)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			if !f.IsExported() || f.Name == "File" || f.Name == "DeclarationList" {
				continue
			}
			walkAST(v.Field(i), visit)
		}
	}
}

// ScriptUIEffect resolves the effect of a ui action script on its host form.
// ok is false when the script is invalid or its effect is not registered for
// the host. A script without ui.effect only uses the plain record APIs and
// needs no more than read permission.
func ScriptUIEffect(script, table string) (string, UIEffect, bool) {
	s, err := ParseUIScript(script)
	if err != nil {
		return "", UIEffect{}, false
	}
	summary := UIEffect{Table: table, Operation: security.Query, Draft: len(s.Effects) > 0, Lifecycle: true}
	for _, key := range s.Effects {
		e, ok := LookupUIEffect(key, table)
		if !ok || e.Handler != "" {
			return key, UIEffect{}, false
		}
		if len(s.Effects) == 1 {
			return key, e, true
		}
		summary.Draft = summary.Draft && e.Draft
		summary.Lifecycle = summary.Lifecycle && (e.Lifecycle || e.Operation == security.Query)
		summary.Pending = summary.Pending || e.Pending
	}
	return "", summary, true
}

// HandlerUIEffect is the registered effect a configured handler shows its
// result in, like the portal certificate dialog of go:f.certificate.
func HandlerUIEffect(content, table string) (string, bool) {
	for key, e := range uiEffects {
		if e.Handler != "" && e.Handler == content && slices.Contains(strings.Fields(e.Table), table) {
			return key, true
		}
	}
	return "", false
}
