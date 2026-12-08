package app

import (
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
	"sync"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func (a *App) decision(r *http.Request, table, action string, id *int64) (security.Decision, error) {
	// A exposes X as its export action; B owns the actual permission bit.
	if action == "X" {
		action = "E"
	}
	op, e := security.OperationFor(action)
	if e != nil {
		return security.Decision{}, e
	}
	if grant, ok := r.Context().Value(managedGrantKey{}).(managedGrant); ok && action == "M" && table == grant.table && (id == nil || *id == grant.id) {
		op = grant.op
	}
	memo, _ := r.Context().Value(decisionMemoKey).(*decisionMemo)
	key := table + "\x00" + action
	if memo != nil && id == nil {
		memo.mu.Lock()
		d, ok := memo.m[key]
		memo.mu.Unlock()
		if ok {
			return d, nil
		}
	}
	d, e := (security.Service{DB: a.db(r.Context())}).Authorize(r.Context(), security.Subject{UserID: current(r).ID},
		security.Resource{Table: table, ObjectID: id}, op)
	if e == nil && memo != nil && id == nil {
		memo.mu.Lock()
		memo.m[key] = d
		memo.mu.Unlock()
	}
	return d, e
}

type memoKey struct{}

var decisionMemoKey = memoKey{}

// decisionMemo caches table-level decisions within one GET request only (never across
// requests, so permission changes and direct data edits take effect immediately).
type decisionMemo struct {
	mu         sync.Mutex
	m          map[string]security.Decision
	subsystems *string
}

// userSubsystems is XHSKY_USER.SUBSYSTEMS (enabled subsystems, empty = all), read once per GET.
func (a *App) userSubsystems(r *http.Request) (string, error) {
	memo, _ := r.Context().Value(decisionMemoKey).(*decisionMemo)
	if memo != nil {
		memo.mu.Lock()
		cached := memo.subsystems
		memo.mu.Unlock()
		if cached != nil {
			return *cached, nil
		}
	}
	var subsystems string
	if err := a.db(r.Context()).QueryRow(r.Context(), `select case when position('@subsystem/' in coalesce(u.subsystems,''))=0 then coalesce(u.subsystems,'')
      else (select string_agg(coalesce(s.name,n.token),',' order by n.pos)
          from unnest(string_to_array(u.subsystems,',')) with ordinality n(token,pos)
          left join xhsky_meta_runtime.sys_subsystem s on trim(n.token)='@subsystem/'||s.id and s.isactive='Y') end
      from public.xhsky_user u where id=$1`,
		current(r).ID).Scan(&subsystems); err != nil {
		if err == pgx.ErrNoRows {
			return "", fail(403, "会话已失效，请重新登录")
		}
		return "", err
	}
	if memo != nil {
		memo.mu.Lock()
		memo.subsystems = &subsystems
		memo.mu.Unlock()
	}
	return subsystems, nil
}

func (a *App) authorizeRecord(r *http.Request, table, action string, id int64) error {
	d, e := a.decision(r, table, action, &id)
	if e != nil {
		return e
	}
	if !d.Allowed {
		return fail(403, d.Reason)
	}
	return nil
}

// authorizeWritten checks a just-written record against the user's permission scope. A plain
// table's FILTER (过滤条件) is a query condition in the original (QueryRequestImpl.includeFilter),
// not a write rule: a record may be saved out of it (e.g. 职称 “可用” unticked under
// FILTER ISACTIVE='Y') and then simply no longer listed. A logical table over a real table
// (REALTABLE_ID) keeps its filter, which decides the records that belong to it.
func (a *App) authorizeWritten(r *http.Request, table, action string, id int64) error {
	registry, err := meta.TransactionRegistry(r.Context(), a.db(r.Context()))
	if err != nil {
		return err
	}
	if registry.RealTable(table) != "" {
		return a.authorizeRecord(r, table, action, id)
	}
	d, e := a.decision(r, table, action, nil)
	if e != nil {
		return e
	}
	if !d.Allowed {
		return fail(403, d.Reason)
	}
	d.LogicalScope = security.Scope{Kind: "true"}
	s, e := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if e != nil {
		return e
	}
	service := security.Service{DB: a.db(r.Context())}
	var where string
	var args []any
	if table == "sys_users" {
		where, args, e = service.WhereAfterUserAssignment(r.Context(), s, d, 1)
	} else {
		where, args, e = service.Where(r.Context(), s, table, d, 1)
	}
	if e != nil {
		return e
	}
	var ok bool
	if e = a.db(r.Context()).QueryRow(r.Context(), "select exists(select 1 from "+meta.Quote(table)+" where id=$1 AND "+where+")",
		append([]any{id}, args...)...).Scan(&ok); e != nil {
		return e
	}
	if !ok {
		return fail(403, "记录不存在或不在允许范围内")
	}
	return nil
}

func (a *App) scope(r *http.Request, table, action string, offset int) (string, []any, error) {
	d, e := a.decision(r, table, action, nil)
	if e != nil {
		return "", nil, e
	}
	if !d.Allowed {
		return "", nil, fail(403, d.Reason)
	}
	s, e := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if e != nil {
		return "", nil, e
	}
	return (security.Service{DB: a.db(r.Context())}).Where(r.Context(), s, table, d, offset)
}
func (a *App) secureModel(r *http.Request, m *Model) error {
	d, e := a.decision(r, m.Name, "Q", nil)
	if e != nil {
		return e
	}
	if !d.Allowed {
		return fail(403, d.Reason)
	}
	if err := a.secureFields(r, m, d); err != nil {
		return err
	}
	if !treeReadable(m, 4) && !treeReadable(m, 5) {
		m.Tree = nil
	}
	if m.Name == "sys_users" {
		for i := range m.Fields {
			f := &m.Fields[i]
			if f.Key == "c_customer_id" {
				f.Required = false
			}
			if f.Key == "isactive" {
				f.Modifiable = false
				if len(f.Mask) == 10 {
					mask := []byte(f.Mask)
					mask[3] = '0'
					f.Mask = string(mask)
				}
			}
		}
	}
	pruneLayouts(m)
	tabs := []Tab{}
	for _, tab := range m.Tabs {
		if a.allow(r, tab.Table, "Q") == nil {
			tabs = append(tabs, tab)
		}
	}
	m.Tabs = tabs
	for _, action := range []string{"A", "M", "D", "V", "S", "P", "U", "G"} {
		if a.allow(r, m.Name, action) != nil {
			m.Mask = strings.ReplaceAll(m.Mask, action, "")
		}
	}
	return nil
}
func (a *App) secureFields(r *http.Request, m *Model, d security.Decision) error {
	m.PolicyVersion = d.PolicyVersion
	fields := []Field{}
	for _, f := range m.Fields {
		cap := d.Fields[strings.ToLower(f.Original)]
		if !cap.Allowed && !f.Link {
			continue
		}
		if len(f.Mask) == 10 {
			mask := []byte(f.Mask)
			for i := range mask {
				if len(cap.Mask) == 10 && cap.Mask[i] != '1' {
					mask[i] = '0'
				}
			}
			f.obtainOnModify = f.Modifiable && mask[2] == '1' && mask[3] == '1'
			if !cap.CreateWritable {
				mask[1] = '0'
			}
			if !cap.EditWritable {
				mask[3] = '0'
			}
			f.Mask = string(mask)
		}
		parts := strings.Split(f.Original, ";")
		if len(parts) > 1 {
			args := append([]any{}, m.Args...)
			expr, err := a.referenceChain(r, m, parts, &args, &f)
			if err != nil {
				return err
			}
			if expr == "" || !readableScene(f) {
				continue
			}
			f.Expr = expr
			m.Args = args
		}

		if f.Key != "id" && !readableScene(f) {
			f.Expr = ""
		}
		fields = append(fields, f)
	}
	m.Fields = fields
	return nil
}

func pruneLayouts(m *Model) {
	for i := range m.Layouts {
		l := &m.Layouts[i]
		// Table-level list defaults (PROPS list_defaults) apply to every layout.
		for key, value := range m.listDefaults {
			if l.Defaults == nil {
				l.Defaults = map[string]any{}
			}
			l.Defaults[key] = value
		}
		for key := range l.Defaults {
			if f := m.field(key); f == nil || f.Expr == "" {
				delete(l.Defaults, key)
			}
		}
		prune := func(items []Selection) []Selection {
			out := []Selection{}
			for _, v := range items {
				if f := m.field(v.Key); f != nil && f.Expr != "" {
					out = append(out, v)
				}
			}
			return out
		}
		l.Conditions = prune(l.Conditions)
		l.Selections = prune(l.Selections)
		orders := l.Orders[:0]
		for _, order := range l.Orders {
			for _, f := range m.Fields {
				if order.C == strings.ToUpper(m.Name)+"."+f.Original && f.Expr != "" {
					orders = append(orders, order)
				}
			}
		}
		l.Orders = orders
	}
}

func readableScene(f Field) bool {
	for _, scene := range []int{4, 5, 6, 7, 8, 9} {
		if bit(f.Mask, scene) {
			return true
		}
	}
	return false
}
