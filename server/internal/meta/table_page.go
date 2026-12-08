package meta

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	SystemCommandsPage = "page:system-commands"
	PortalPage         = "page:portal"
	ManagedPage        = "page:managed"
)

// Navigation target kinds written in the url of a subsystem, menu category,
// directory or form (plan I, I1). Pages are custom front-end pages.
const (
	NavPage   = "page"
	NavReport = "report"
	NavPortal = "portal"
	NavTable  = "table"
)

// NavTarget is a parsed url. Props holds the scalar page parameters.
type NavTarget struct {
	Kind   string
	Key    string // page key ns:name, or the lower-case form name of a table target
	ID     int64  // report or portal id
	Layout int64  // table target: published list layout id
	Bound  bool   // report target: use the bound report template (template=1)
	Props  map[string]any
}

var (
	navURLPattern   = regexp.MustCompile(`^([a-z][a-z0-9_-]*):([^?]*)(?:\?(.*))?$`)
	pageNamePart    = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	pagePropName    = regexp.MustCompile(`^[a-z][a-zA-Z0-9_]*$`)
	pagePropValue   = regexp.MustCompile(`^-?[0-9]{1,15}$`)
	reservedSchemes = []string{"http", "https", "javascript", "vbscript", "data", "file", "mailto", "ftp", "blob", "about", "command", "new", "list", "edit", "url"}
	// Framework or DOM attributes must never reach a component through v-bind.
	reservedProps = []string{"constructor", "prototype", "ref", "key", "is", "class", "style", "innerHTML", "textContent", "target", "label", "ref_for", "ref_key"}
)

// ParseNavURL reads a navigation url. ok is false for an empty value and for
// values that are not navigation targets (web links, relative paths); err is
// set when the value is written as a target but is malformed.
func ParseNavURL(raw string) (t NavTarget, ok bool, err error) {
	raw = strings.TrimSpace(raw)
	m := navURLPattern.FindStringSubmatch(raw)
	if m == nil || slices.Contains(reservedSchemes, m[1]) {
		return t, false, nil
	}
	scheme, name, query := m[1], m[2], m[3]
	params, err := navParams(query, strings.Contains(raw, "?"))
	if err != nil {
		return t, true, err
	}
	switch scheme {
	case NavReport, NavPortal:
		id, e := strconv.ParseInt(name, 10, 64)
		if e != nil || id <= 0 || strconv.FormatInt(id, 10) != name {
			return t, true, fmt.Errorf("%s: 后须为正整数 ID", scheme)
		}
		t = NavTarget{Kind: scheme, ID: id}
		for k, v := range params {
			if scheme == NavReport && k == "template" && (v == "1" || v == "0") {
				t.Bound = v == "1"
				continue
			}
			return t, true, fmt.Errorf("不支持的参数：%s", k)
		}
	case NavTable:
		if !ValidIdentifier(strings.ToLower(name)) {
			return t, true, fmt.Errorf("table: 后须为表单名")
		}
		t = NavTarget{Kind: NavTable, Key: strings.ToLower(name)}
		for k, v := range params {
			id, e := strconv.ParseInt(v, 10, 64)
			if k != "layout" || e != nil || id <= 0 {
				return t, true, fmt.Errorf("不支持的参数：%s", k)
			}
			t.Layout = id
		}
	default:
		if !pageNamePart.MatchString(name) || len(scheme)+1+len(name) > 128 {
			return t, true, fmt.Errorf("页面标识须为 命名空间:名称")
		}
		t = NavTarget{Kind: NavPage, Key: scheme + ":" + name, Props: map[string]any{}}
		for k, v := range params {
			if !pagePropName.MatchString(k) || strings.HasPrefix(strings.ToLower(k), "on") || slices.Contains(reservedProps, k) {
				return t, true, fmt.Errorf("页面参数名无效：%s", k)
			}
			t.Props[k] = PageParamValue(v)
		}
		if t.Key == ManagedPage && !ValidIdentifier(strings.ToLower(str(t.Props["table"]))) {
			return t, true, fmt.Errorf("受管页面需要目标表单参数 table")
		}
	}
	return t, true, nil
}

// PageParamValue types a page parameter: integers and true/false are passed as
// numbers and booleans (portalId=12), everything else as text.
func PageParamValue(v string) any {
	switch {
	case pagePropValue.MatchString(v):
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	case v == "true" || v == "false":
		return v == "true"
	}
	return v
}

// Parameters are scalar: each name appears once and carries one plain value.
func navParams(query string, marked bool) (map[string]string, error) {
	params := map[string]string{}
	if query == "" {
		if marked {
			return nil, fmt.Errorf("参数为空")
		}
		return params, nil
	}
	for _, part := range strings.Split(query, "&") {
		k, v, assigned := strings.Cut(part, "=")
		key, e1 := url.QueryUnescape(k)
		value, e2 := url.QueryUnescape(v)
		if !assigned || e1 != nil || e2 != nil || key == "" || strings.ContainsAny(key, "[]{}.") {
			return nil, fmt.Errorf("参数格式无效：%s", part)
		}
		if _, dup := params[key]; dup {
			return nil, fmt.Errorf("参数只能是标量：%s 重复", key)
		}
		params[key] = value
	}
	return params, nil
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// TablePage returns the page key a form url opens, also for page keys the
// front end may not know (it reports those itself).
func TablePage(raw string) string {
	if t, ok, err := ParseNavURL(raw); ok && err == nil && t.Kind == NavPage {
		return t.Key
	}
	return ""
}
