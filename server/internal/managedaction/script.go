package managedaction

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dop251/goja"
	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"

	"xh-sky/server/internal/security"
)

// Limits of one managed action script (I2). A script runs once per source row
// inside the action's transaction; the limits apply to that run.
const (
	// MaxScript bounds the text of a managed action script.
	MaxScript = 50000
	// MaxScriptCalls bounds the record API calls (param, get, select, find,
	// query, create, update, remove) of one run.
	MaxScriptCalls = 2000
	// MaxQueryRows is the largest limit of api.query.
	MaxQueryRows = MaxBatchRows
	// DefaultQueryRows is the limit of api.query without one.
	DefaultQueryRows = 100
)

// ScriptTimeout bounds the wall-clock time of one run, record API calls
// included.
const ScriptTimeout = 10 * time.Second

// Ref addresses one record. The script receives refs from the API and passes
// them back; every use is authorized again, so a forged ref grants nothing.
type Ref struct {
	Table string `json:"table"`
	ID    int64  `json:"id"`
}

// Filter is one condition of api.find / api.query: the field equals (eq) or
// differs from (ne) the value; a nil value means "is null".
type Filter struct {
	Field string
	Op    string
	Value any
}

// Host executes the record API as the caller, inside the action transaction,
// through the generic permission, field mask, validation, callback and audit
// paths. Its errors end the run and are returned unchanged.
type Host interface {
	Param(key string) (any, error)
	Get(ref Ref, field string) (any, error)
	Select(table string, id int64) (Ref, error)
	Find(table string, where []Filter) (Ref, error)
	Query(table string, where []Filter, limit int) ([]Ref, error)
	Create(table string, values map[string]any, controlled []string) (Ref, error)
	Update(ref Ref, values map[string]any, controlled []string) (Ref, error)
	Remove(ref Ref) error
}

// ScriptEnv is the context of one run: the source record and the whole selection.
type ScriptEnv struct {
	Record Ref
	IDs    []int64
	Now    time.Time
}

// ScriptResult is what the script returns: a record to open and a message.
type ScriptResult struct {
	Open    *Ref
	Message string
}

const (
	scriptName   = "action.js"
	scriptPrefix = "(function (api) {"
	scriptSuffix = "\n})"
)

// CompileScript checks a managed action script. Syntax errors name the line
// and column in the script text.
func CompileScript(src string) error {
	_, err := compileScript(src)
	return err
}

func compileScript(src string) (*goja.Program, error) {
	if strings.TrimSpace(src) == "" {
		return nil, fmt.Errorf("受管动作脚本为空")
	}
	if len(src) > MaxScript {
		return nil, fmt.Errorf("受管动作脚本超过 %d 字节", MaxScript)
	}
	// The script is the body of a function, so return is allowed. The wrapper
	// shares the first line, keeping the script's line numbers.
	parsed, err := goja.Parse(scriptName, scriptPrefix+src+scriptSuffix, parser.WithDisableSourceMaps)
	if err != nil {
		return nil, fmt.Errorf("受管动作脚本语法错误：%s", compileError(err, src))
	}
	if len(parsed.Body) != 1 {
		return nil, fmt.Errorf("受管动作脚本第 1 行：脚本须为完整的函数体")
	}
	stmt, ok := parsed.Body[0].(*ast.ExpressionStatement)
	if !ok {
		return nil, fmt.Errorf("受管动作脚本第 1 行：脚本须为完整的函数体")
	}
	fn, ok := stmt.Expression.(*ast.FunctionLiteral)
	if !ok || int(fn.Body.RightBrace) != parsed.File.Base()+len(scriptPrefix+src+"\n") {
		return nil, fmt.Errorf("受管动作脚本第 1 行：脚本须为完整的函数体")
	}
	program, err := goja.CompileAST(parsed, true)
	if err != nil {
		return nil, fmt.Errorf("受管动作脚本语法错误：%s", compileError(err, src))
	}
	return program, nil
}

func compileError(err error, src string) string {
	var syntax *goja.CompilerSyntaxError
	var reference *goja.CompilerReferenceError
	var c *goja.CompilerError
	switch {
	case errors.As(err, &syntax):
		c = &syntax.CompilerError
	case errors.As(err, &reference):
		c = &reference.CompilerError
	default:
		return err.Error()
	}
	if c.File == nil {
		return c.Message
	}
	p := c.File.Position(c.Offset)
	if p.Line > strings.Count(src, "\n")+1 {
		return fmt.Sprintf("第 %d 行末：%s", strings.Count(src, "\n")+1, c.Message)
	}
	return fmt.Sprintf("%s %s", at(p.Line, p.Column), c.Message)
}

func at(line, column int) string {
	if line == 1 {
		column -= utf8.RuneCountInString(scriptPrefix)
	}
	if column < 1 {
		column = 1
	}
	return fmt.Sprintf("第 %d 行第 %d 列", line, column)
}

// errTimeout is the interrupt value of the time limit.
var errTimeout = errors.New("timeout")

type scriptRun struct {
	ctx          context.Context
	rt           *goja.Runtime
	host         Host
	env          ScriptEnv
	calls        int
	fatal        error
	freezeObject goja.Callable
}

// RunScript runs a managed action script for one source row. A host error, a
// business error raised by api.fail and the limits end the run; a script
// cannot catch them. Script errors name the line and column.
func RunScript(ctx context.Context, src string, env ScriptEnv, host Host) (ScriptResult, error) {
	return runScript(ctx, src, env, host, ScriptTimeout)
}

func runScript(ctx context.Context, src string, env ScriptEnv, host Host, timeout time.Duration) (ScriptResult, error) {
	program, err := compileScript(src)
	if err != nil {
		return ScriptResult{}, security.Invalid(err.Error())
	}
	if env.Now.IsZero() {
		env.Now = time.Now()
	}
	rt := goja.New()
	rt.SetMaxCallStackSize(200)
	rt.SetParserOptions(parser.WithDisableSourceMaps)
	x := &scriptRun{ctx: ctx, rt: rt, host: host, env: env}
	x.freezeObject, _ = goja.AssertFunction(rt.Get("Object").ToObject(rt).Get("freeze"))
	api := x.api()
	timer := time.AfterFunc(timeout, func() { rt.Interrupt(errTimeout) })
	defer timer.Stop()
	stop := context.AfterFunc(ctx, func() { rt.Interrupt(ctx.Err()) })
	defer stop()

	value, err := rt.RunProgram(program)
	var result goja.Value
	if err == nil {
		fn, ok := goja.AssertFunction(value)
		if !ok {
			return ScriptResult{}, security.Invalid("受管动作脚本须为函数体")
		}
		result, err = fn(goja.Undefined(), api)
	}
	if x.fatal != nil {
		return ScriptResult{}, x.fatal
	}
	if err != nil {
		return ScriptResult{}, x.scriptError(err)
	}
	// Accessors in a returned object still run JavaScript. Read the result
	// inside a VM call so exceptions and interrupts follow the usual path.
	var out ScriptResult
	var resultErr error
	read, _ := goja.AssertFunction(rt.ToValue(func(goja.FunctionCall) goja.Value {
		out, resultErr = x.result(result)
		return goja.Undefined()
	}))
	_, err = read(goja.Undefined())
	if x.fatal != nil {
		return ScriptResult{}, x.fatal
	}
	if err != nil {
		return ScriptResult{}, x.scriptError(err)
	}
	if resultErr != nil {
		return ScriptResult{}, &ScriptError{Position: fmt.Sprintf("第 %d 行（返回值）", strings.Count(strings.TrimRight(src, " \r\t\n"), "\n")+1), Err: resultErr}
	}
	return out, nil
}

// ScriptError preserves the underlying status and safe message while adding
// the location of the call that failed.
type ScriptError struct {
	Position string
	Err      error
}

func (e *ScriptError) WithMessage(message string) string {
	return "受管动作脚本" + e.Position + "：" + message
}
func (e *ScriptError) Error() string { return e.WithMessage(e.Err.Error()) }
func (e *ScriptError) Unwrap() error { return e.Err }

func located(frames []goja.StackFrame, err error) error {
	for _, f := range frames {
		if f.SrcName() == scriptName {
			p := f.Position()
			return &ScriptError{Position: at(p.Line, p.Column), Err: err}
		}
	}
	return err
}

func timeoutError() error {
	return security.Invalid(fmt.Sprintf("受管动作脚本执行超过 %s，已中止", ScriptTimeout))
}

func (x *scriptRun) scriptError(err error) error {
	var interrupted *goja.InterruptedError
	if errors.As(err, &interrupted) {
		if interrupted.Value() == errTimeout || interrupted.Value() == context.DeadlineExceeded {
			return located(interrupted.Stack(), timeoutError())
		}
		if e, ok := interrupted.Value().(error); ok {
			return e
		}
	}
	var overflow *goja.StackOverflowError
	if errors.As(err, &overflow) {
		return located(overflow.Stack(), security.Invalid("受管动作脚本调用层次过深"))
	}
	var exception *goja.Exception
	if errors.As(err, &exception) {
		// A thrown object's string conversion can itself throw. Run it
		// under the VM's exception handler and keep the original stack.
		describe, _ := goja.AssertFunction(x.rt.ToValue(func(goja.FunctionCall) goja.Value {
			return x.rt.ToValue(exception.Value().String())
		}))
		msg := "脚本抛出异常"
		if v, e := describe(goja.Undefined()); e == nil {
			msg = v.String()
		}
		return located(exception.Stack(), security.Invalid(msg))
	}
	return security.Invalid("受管动作脚本执行错误：" + err.Error())
}

// stopWith ends the run with err: later instructions are interrupted and the
// error is returned even when the script catches the exception.
func (x *scriptRun) stopWith(err error) {
	if x.fatal == nil {
		if errors.Is(x.ctx.Err(), context.DeadlineExceeded) {
			err = timeoutError()
		}
		x.fatal = located(x.rt.CaptureCallStack(0, nil), err)
	}
	x.rt.Interrupt(x.fatal)
	panic(x.rt.ToValue("动作已中止"))
}

// hostCall counts a record API call and runs it.
func (x *scriptRun) hostCall() {
	if x.fatal != nil {
		x.stopWith(x.fatal)
	}
	if err := x.ctx.Err(); err != nil {
		x.stopWith(err)
	}
	x.calls++
	if x.calls > MaxScriptCalls {
		x.stopWith(security.Invalid(fmt.Sprintf("受管动作脚本调用记录接口超过 %d 次，已中止", MaxScriptCalls)))
	}
}

func (x *scriptRun) must(err error) {
	if err != nil {
		x.stopWith(err)
	}
}

func (x *scriptRun) invalid(format string, args ...any) {
	x.stopWith(security.Invalid(fmt.Sprintf(format, args...)))
}

func (x *scriptRun) refValue(r Ref) goja.Value {
	o := x.rt.NewObject()
	_ = o.Set("table", r.Table)
	_ = o.Set("id", r.ID)
	x.freeze(o)
	return o
}

func (x *scriptRun) freeze(o *goja.Object) {
	if _, err := x.freezeObject(goja.Undefined(), o); err != nil {
		panic(err)
	}
}

func (x *scriptRun) api() *goja.Object {
	rt := x.rt
	api := rt.NewObject()
	set := func(name string, fn func(goja.FunctionCall) goja.Value) { _ = api.Set(name, fn) }
	_ = api.Set("record", x.refValue(x.env.Record))
	ids := make([]any, len(x.env.IDs))
	for i, id := range x.env.IDs {
		ids[i] = id
	}
	list := rt.NewArray(ids...)
	x.freeze(list)
	_ = api.Set("ids", list)

	set("param", func(c goja.FunctionCall) goja.Value {
		key := x.text(c.Argument(0), "参数键")
		x.hostCall()
		v, err := x.host.Param(key)
		x.must(err)
		return rt.ToValue(v)
	})
	get := func(r Ref, field string) goja.Value {
		x.hostCall()
		v, err := x.host.Get(r, strings.ToLower(field))
		x.must(err)
		return rt.ToValue(v)
	}
	set("get", func(c goja.FunctionCall) goja.Value {
		return get(x.ref(c.Argument(0)), x.text(c.Argument(1), "字段名"))
	})
	set("field", func(c goja.FunctionCall) goja.Value {
		return get(x.env.Record, x.text(c.Argument(0), "字段名"))
	})
	set("id", func(c goja.FunctionCall) goja.Value { return rt.ToValue(x.id(c.Argument(0))) })
	set("select", func(c goja.FunctionCall) goja.Value {
		table, id := x.table(c.Argument(0)), x.id(c.Argument(1))
		x.hostCall()
		r, err := x.host.Select(table, id)
		x.must(err)
		return x.refValue(r)
	})
	set("find", func(c goja.FunctionCall) goja.Value {
		table, where := x.table(c.Argument(0)), x.where(c.Argument(1))
		if len(where) == 0 {
			x.invalid("api.find 需要至少一个条件")
		}
		x.hostCall()
		r, err := x.host.Find(table, where)
		x.must(err)
		return x.refValue(r)
	})
	set("query", func(c goja.FunctionCall) goja.Value {
		table, where := x.table(c.Argument(0)), x.where(c.Argument(1))
		limit := DefaultQueryRows
		if o := x.options(c.Argument(2), "limit"); o["limit"] != nil {
			n, ok := integral(x.primitive(o["limit"]))
			if !ok || n < 1 || n > MaxQueryRows {
				x.invalid("api.query 的 limit 须为 1–%d", MaxQueryRows)
			}
			limit = int(n)
		}
		x.hostCall()
		refs, err := x.host.Query(table, where, limit)
		x.must(err)
		values := make([]any, len(refs))
		for i, r := range refs {
			values[i] = x.refValue(r)
		}
		return rt.NewArray(values...)
	})
	set("create", func(c goja.FunctionCall) goja.Value {
		table, values, controlled := x.table(c.Argument(0)), x.values(c.Argument(1)), x.controlled(c.Argument(2))
		x.hostCall()
		r, err := x.host.Create(table, values, controlled)
		x.must(err)
		return x.refValue(r)
	})
	set("update", func(c goja.FunctionCall) goja.Value {
		r, values, controlled := x.ref(c.Argument(0)), x.values(c.Argument(1)), x.controlled(c.Argument(2))
		if len(values) == 0 {
			x.invalid("api.update 需要至少一个字段")
		}
		x.hostCall()
		r, err := x.host.Update(r, values, controlled)
		x.must(err)
		return x.refValue(r)
	})
	set("remove", func(c goja.FunctionCall) goja.Value {
		r := x.ref(c.Argument(0))
		x.hostCall()
		x.must(x.host.Remove(r))
		return goja.Undefined()
	})
	set("fail", func(c goja.FunctionCall) goja.Value {
		message := strings.TrimSpace(c.Argument(0).String())
		if goja.IsUndefined(c.Argument(0)) || goja.IsNull(c.Argument(0)) || message == "" {
			message = "动作未完成"
		}
		if r := []rune(message); len(r) > 500 {
			message = string(r[:500])
		}
		x.stopWith(security.Invalid(message))
		return nil
	})
	set("text", func(c goja.FunctionCall) goja.Value { return rt.ToValue(textOf(x.primitive(c.Argument(0)))) })
	set("number", func(c goja.FunctionCall) goja.Value {
		if n, ok := number(x.primitive(c.Argument(0))); ok {
			return rt.ToValue(n)
		}
		return goja.Null()
	})
	set("round", func(c goja.FunctionCall) goja.Value {
		n, ok := number(x.primitive(c.Argument(0)))
		if !ok {
			return goja.Null()
		}
		digits, valid := integral(x.primitive(c.Argument(1)))
		if !goja.IsUndefined(c.Argument(1)) && !valid || digits < 0 || digits > 10 {
			x.invalid("api.round 的小数位须为 0–10")
		}
		scale := math.Pow(10, float64(digits))
		return rt.ToValue(math.Round(n*scale) / scale)
	})
	set("today", func(goja.FunctionCall) goja.Value { return rt.ToValue(x.env.Now.Format(time.DateOnly)) })
	set("now", func(goja.FunctionCall) goja.Value { return rt.ToValue(x.env.Now.Format(time.RFC3339)) })
	set("addDays", func(c goja.FunctionCall) goja.Value {
		d := x.date(c.Argument(0))
		n, ok := integral(x.primitive(c.Argument(1)))
		if !ok || n < -36500 || n > 36500 {
			x.invalid("api.addDays 的天数须为整数")
		}
		return rt.ToValue(d.AddDate(0, 0, int(n)).Format(time.DateOnly))
	})
	set("daysBetween", func(c goja.FunctionCall) goja.Value {
		a, b := x.date(c.Argument(0)), x.date(c.Argument(1))
		return rt.ToValue(int64(math.Round(b.Sub(a).Hours() / 24)))
	})
	x.freeze(api)
	return api
}

// Export only JS primitives and native dates. Never recursively export script-owned objects.
func (x *scriptRun) primitive(v goja.Value) any {
	if v == nil {
		return nil
	}
	if o, ok := v.(*goja.Object); ok && o.ClassName() != "Date" {
		x.invalid("需要标量值")
	}
	return v.Export()
}

func (x *scriptRun) text(v goja.Value, what string) string {
	if v == nil {
		x.invalid("%s须为非空字符串", what)
	}
	s, ok := v.(goja.String)
	if !ok || strings.TrimSpace(s.String()) == "" {
		x.invalid("%s须为非空字符串", what)
	}
	return s.String()
}

func (x *scriptRun) table(v goja.Value) string {
	return strings.ToLower(x.text(v, "表名"))
}

func (x *scriptRun) ref(v goja.Value) Ref {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		x.invalid("引用的对象为空")
	}
	o := x.object(v, "引用的对象")
	table := x.text(o.Get("table"), "引用的表名")
	id, ok := integral(x.primitive(o.Get("id")))
	if table == "" || !ok || id < 1 {
		x.invalid("引用的对象无效")
	}
	return Ref{Table: strings.ToLower(table), ID: id}
}

// id reads an object ID: a number, its text, or a ref.
func (x *scriptRun) id(v goja.Value) int64 {
	if o, ok := v.(*goja.Object); ok {
		v = o.Get("id")
	}
	value := x.primitive(v)
	if s, ok := value.(string); ok {
		value = strings.TrimSpace(s)
	}
	id, ok := integral(value)
	if !ok || id < 1 {
		x.invalid("请选择有效目标对象")
	}
	return id
}

func (x *scriptRun) object(v goja.Value, what string) *goja.Object {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	o, ok := v.(*goja.Object)
	if !ok || o.ClassName() != "Object" {
		x.invalid("%s须为对象", what)
	}
	return o
}

// where reads conditions: an object {field: value | {eq: v} | {ne: v}}, or an
// array of [field, "eq" | "ne", value] for several conditions on one field.
func (x *scriptRun) where(v goja.Value) []Filter {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	if o, ok := v.(*goja.Object); ok && o.ClassName() == "Array" {
		var where []Filter
		for _, key := range o.Keys() {
			item, ok := o.Get(key).(*goja.Object)
			if !ok || item.ClassName() != "Array" {
				x.invalid("数组形式的查询条件须为 [字段, 操作, 值]")
			}
			n, _ := integral(item.Get("length").Export())
			field := x.text(item.Get("0"), "字段名")
			op := x.text(item.Get("1"), "操作")
			if n != 3 || field == "" || op != "eq" && op != "ne" {
				x.invalid("数组形式的查询条件须为 [字段, \"eq\" 或 \"ne\", 值]")
			}
			where = append(where, Filter{Field: strings.ToLower(field), Op: op, Value: x.scalar(item.Get("2"), field)})
		}
		if len(where) > 32 {
			x.invalid("查询条件最多 32 个")
		}
		return where
	}
	o := x.object(v, "查询条件")
	var where []Filter
	for _, key := range o.Keys() {
		f := Filter{Field: strings.ToLower(key), Op: "eq"}
		value := o.Get(key)
		if cond, ok := value.(*goja.Object); ok && cond.ClassName() == "Object" && cond.Get("table") == nil {
			keys := cond.Keys()
			if len(keys) != 1 || keys[0] != "eq" && keys[0] != "ne" {
				x.invalid("查询条件 %s 只支持值、{eq: 值} 或 {ne: 值}", key)
			}
			f.Op, value = keys[0], cond.Get(keys[0])
		}
		f.Value = x.scalar(value, key)
		where = append(where, f)
	}
	if len(where) > 32 {
		x.invalid("查询条件最多 32 个")
	}
	return where
}

func (x *scriptRun) values(v goja.Value) map[string]any {
	o := x.object(v, "字段值")
	values := map[string]any{}
	if o == nil {
		return values
	}
	for _, key := range o.Keys() {
		values[strings.ToLower(key)] = x.scalar(o.Get(key), key)
	}
	if len(values) > 64 {
		x.invalid("一次最多写入 64 个字段")
	}
	return values
}

// scalar converts a field value: null, text, number, boolean, a date or a ref (its ID).
func (x *scriptRun) scalar(v goja.Value, key string) any {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	if o, ok := v.(*goja.Object); ok && o.ClassName() == "Object" {
		if o.Get("table") == nil {
			x.invalid("字段 %s 的值须为标量或对象引用", key)
		}
		return x.ref(o).ID
	}
	switch value := x.primitive(v).(type) {
	case string, bool, int64:
		return value
	case float64:
		if math.IsNaN(value) || math.IsInf(value, 0) {
			x.invalid("字段 %s 的值不是有效数字", key)
		}
		if value == math.Trunc(value) && math.Abs(value) < 1<<53 {
			return int64(value)
		}
		return value
	case time.Time:
		return value.Format(time.RFC3339Nano)
	}
	x.invalid("字段 %s 的值须为文本、数字、布尔、日期、对象引用或 null", key)
	return nil
}

func (x *scriptRun) options(v goja.Value, allowed ...string) map[string]goja.Value {
	o := x.object(v, "选项")
	options := map[string]goja.Value{}
	if o == nil {
		return options
	}
	for _, key := range o.Keys() {
		ok := false
		for _, a := range allowed {
			ok = ok || a == key
		}
		if !ok {
			x.invalid("不支持的选项 %s", key)
		}
		options[key] = o.Get(key)
	}
	return options
}

func (x *scriptRun) controlled(v goja.Value) []string {
	raw, ok := x.options(v, "controlled")["controlled"]
	if !ok || raw == nil {
		return nil
	}
	list, ok := raw.(*goja.Object)
	if !ok || list.ClassName() != "Array" {
		x.invalid("controlled 须为字段名数组")
	}
	n := list.Get("length").ToInteger()
	if n > 64 {
		x.invalid("一次最多写入 64 个字段")
	}
	var fields []string
	for i := int64(0); i < n; i++ {
		field := x.text(list.Get(strconv.FormatInt(i, 10)), "受控字段名")
		fields = append(fields, strings.ToLower(field))
	}
	return fields
}

func (x *scriptRun) date(v goja.Value) time.Time {
	switch value := x.primitive(v).(type) {
	case time.Time:
		return value
	case string:
		s := strings.TrimSpace(value)
		if len(s) >= 10 {
			if d, err := time.ParseInLocation(time.DateOnly, s[:10], x.env.Now.Location()); err == nil {
				return d
			}
		}
	}
	x.invalid("日期须为 YYYY-MM-DD 开头的文本")
	return time.Time{}
}

func (x *scriptRun) result(v goja.Value) (ScriptResult, error) {
	var r ScriptResult
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return r, nil
	}
	o, ok := v.(*goja.Object)
	if !ok || o.ClassName() != "Object" {
		return r, security.Invalid("受管动作脚本的返回值须为对象 {open, message}")
	}
	for _, key := range o.Keys() {
		value := o.Get(key)
		switch key {
		case "open":
			if goja.IsUndefined(value) || goja.IsNull(value) {
				continue
			}
			ref := x.object(value, "导航对象")
			table := x.text(ref.Get("table"), "导航表名")
			id, ok := integral(x.primitive(ref.Get("id")))
			if table == "" || !ok || id < 1 {
				return r, security.Invalid("受管动作脚本返回的 open 须为对象引用")
			}
			r.Open = &Ref{Table: strings.ToLower(table), ID: id}
		case "message":
			if goja.IsUndefined(value) || goja.IsNull(value) {
				continue
			}
			s, ok := x.primitive(value).(string)
			if !ok {
				return r, security.Invalid("受管动作脚本返回的 message 须为文本")
			}
			if runes := []rune(s); len(runes) > 500 {
				s = string(runes[:500])
			}
			r.Message = s
		default:
			return r, security.Invalid("受管动作脚本的返回值只能包含 open、message")
		}
	}
	return r, nil
}

func integral(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		if n == math.Trunc(n) && math.Abs(n) < 1<<53 {
			return int64(n), true
		}
	case string:
		i, err := strconv.ParseInt(n, 10, 64)
		return i, err == nil
	}
	return 0, false
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return 0, false
}

// textOf is the text form steps compared conditions with: null is empty.
func textOf(v any) string {
	switch value := v.(type) {
	case nil:
		return ""
	case string:
		return value
	case int64:
		return strconv.FormatInt(value, 10)
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(value)
	case time.Time:
		return value.Format(time.RFC3339Nano)
	}
	return fmt.Sprint(v)
}
