package packagebundle

import "testing"

func TestPackagePlan(t *testing.T) {
	options := Item{Key: "colors", Type: "options", Phase: "define", Source: 1, Policy: "preserve", Values: map[string]string{"name": "颜色"}}
	value := Item{Key: "blue", Type: "option", Phase: "define", Source: 1, Policy: "preserve", Refs: map[string]string{"sys_limitvalue_group_id": "colors"}, Values: map[string]string{"value": "B"}}
	good := Manifest{"demo", 1, []Item{value, options}}
	order, err := good.Plan()
	if err != nil || order[0].Key != "colors" {
		t.Fatal(order, err)
	}
	for _, change := range []func(*Item){
		func(i *Item) { i.Type = "xhsky_user" }, func(i *Item) { i.Key = "colors" }, func(i *Item) { i.Source = 2 },
		func(i *Item) { i.Phase = "authorize" }, func(i *Item) { i.Refs = map[string]string{"sys_limitvalue_group_id": "blue"} },
		func(i *Item) { i.Depends = []string{"missing"} }, func(i *Item) { i.Values = map[string]string{"value": "B", "ownerid": "1"} },
		func(i *Item) { i.Depends = []string{"blue"} }, func(i *Item) { i.File = &File{Name: "x.jrxml"} },
	} {
		m := Manifest{"demo", 1, []Item{value, options}}
		change(&m.Items[0])
		if _, err = m.Plan(); err == nil {
			t.Fatal(m.Items[0])
		}
	}
	f := &File{"x.jrxml", []byte("<jasperReport name=\"test\"/>"), "invalid"}
	m := Manifest{"demo", 1, []Item{{Key: "print", Type: "report", Phase: "define", Source: 1, Policy: "fail", Values: map[string]string{"name": "打印"}, File: f}}}
	if _, err = m.Plan(); err == nil {
		t.Fatal("accepted altered file")
	}
	f.SHA256 = Digest(f.Content)
	if _, err = m.Plan(); err != nil {
		t.Fatal(err)
	}
}

func TestPackageSubreportMapping(t *testing.T) {
	raw := []byte(`<jasperReport><detail><subreportExpression><![CDATA["t172"]]></subreportExpression><!--t172--></detail></jasperReport>`)
	encoded, err := MapSubreports(raw, func(ref string) (string, error) {
		if ref != "t172" {
			t.Fatal(ref)
		}
		return "key:child", nil
	})
	if err != nil || string(encoded) != `<jasperReport><detail><subreportExpression>"key:child"</subreportExpression><!--t172--></detail></jasperReport>` {
		t.Fatal(string(encoded), err)
	}
	_, err = MapSubreports([]byte(`<subreportExpression>$F{child}</subreportExpression>`), func(string) (string, error) { t.Fatal("unmapped dynamic reference"); return "", nil })
	if err == nil {
		t.Fatal("accepted dynamic reference")
	}
}

func TestPackagePrivateData(t *testing.T) {
	for _, it := range []Item{
		{Type: "seed", Values: map[string]string{"ownerid": "99"}},
		{Type: "group", Values: map[string]string{"name": "real"}},
		{Type: "sequence", Values: map[string]string{"name": "sequence", "currentnext": "123"}},
		{Type: "field", Refs: map[string]string{"ref_column_id": "external", "sys_table_id": "example"}, Values: map[string]string{"dbname": "manager", "coltype": "number(10)", "defaultvalue": "123"}},
		{Type: "form", Values: map[string]string{"name": "xhsky_package_install"}},
	} {
		it.Key = "sample"
		it.Source = 1
		it.Phase = Phase(it.Type)
		it.Policy = "fail"
		m := Manifest{"demo", 1, []Item{it}}
		if _, err := m.Plan(); err == nil {
			t.Fatal(it)
		}
	}
}

func TestPackageArchive(t *testing.T) {
	raw := []byte(`{"key":"example","version":1,"items":[{"key":"role","type":"group","phase":"authorize","source_version":1,"conflict":"fail"}]}`)
	a := Pack(raw)
	m, err := a.Open()
	if err != nil || m.Key != "example" {
		t.Fatal(m, err)
	}
	a.Content += " "
	if _, err = a.Open(); err == nil {
		t.Fatal("accepted modified manifest bytes")
	}
	a = Pack(append(raw, []byte(" {}")...))
	if _, err = a.Open(); err == nil {
		t.Fatal("accepted a trailing document")
	}
}

// H12: the removed dashboard and board kinds are unknown package types.
func TestPackageRemovedDashboardKinds(t *testing.T) {
	for _, kind := range []string{"view-layout", "dashboard-widget", "dashboard-scope"} {
		if _, ok := Kinds[kind]; ok {
			t.Fatal("kind still registered", kind)
		}
		items := []Item{{Key: "x", Type: kind, Phase: "define", Source: 1, Policy: "preserve", Values: map[string]string{"name": "x"}}}
		if _, err := (Manifest{"demo", 1, items}).Plan(); err == nil {
			t.Fatal("accepted removed kind", kind)
		}
	}
	if JSONColumn("sys_dashboard_widget", "detail") || JSONColumn("sys_dashboard_scope", "relation_rules") {
		t.Fatal("dashboard JSON columns still declared")
	}
}

// H10: G3 state configuration, page portals and categories of an existing subsystem.
func TestPackageStateAndNavigation(t *testing.T) {
	item := func(key, kind string, refs, values map[string]string) Item {
		return Item{Key: key, Type: kind, Phase: "define", Source: 1, Policy: "preserve", Refs: refs, Values: values}
	}
	base := []Item{
		item("form.deal", "base-form", nil, map[string]string{"name": "demo_deal"}),
		item("action.close", "base-action", nil, map[string]string{"form": "demo_deal", "name": "CLOSE"}),
		item("subsystem", "base-subsystem", nil, map[string]string{"name": "业务"}),
		item("category", "category", map[string]string{"sys_subsystem_id": "subsystem"}, map[string]string{"name": "工作空间"}),
	}
	plan := func(extra ...Item) error {
		_, err := Manifest{"demo", 1, append(append([]Item{}, base...), extra...)}.Plan()
		return err
	}
	good := []Item{
		item("model", "state-model", map[string]string{"sys_table_id": "form.deal"}, map[string]string{"definition": `{"field":"stage"}`}),
		item("won", "transition", map[string]string{"sys_table_id": "form.deal", "action_id": "action.close", "after_action_id": "action.close"},
			map[string]string{"code": "won", "definition": `{"source":"$open","target":"WON","input_fields":[{"field":"note"}]}`}),
		item("lock", "state-lock", map[string]string{"sys_table_id": "form.deal"}, map[string]string{"code": "lock", "definition": `{"state":"$terminal","field":"amount","operation":"update","child":""}`}),
		// I1: directories and subsystems carry the page in url.
		item("home", "directory", map[string]string{"sys_tablecategory_id": "category"},
			map[string]string{"name": "首页", "url": "crm:home?title=首页", "nav_home": "true"}),
		item("board", "directory", map[string]string{"sys_tablecategory_id": "category"},
			map[string]string{"name": "看板", "url": "table:demo_deal"}),
		item("literal", "directory", map[string]string{"sys_tablecategory_id": "category"}, map[string]string{"name": "x", "url": "page:portal?portalId=7"}),
		item("report", "directory", map[string]string{"sys_tablecategory_id": "category"}, map[string]string{"name": "r", "url": "report:5"}),
		item("portal_url", "subsystem", nil, map[string]string{"name": "p", "url": "portal:3"}),
		item("layout", "directory", map[string]string{"sys_tablecategory_id": "category"}, map[string]string{"name": "l", "url": "table:demo_deal?layout=4"}),
		item("module", "subsystem", nil, map[string]string{"name": "模块", "url": "crm:home"}),
	}
	if err := plan(good...); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Item{
		item("raw", "transition", map[string]string{"sys_table_id": "form.deal"}, map[string]string{"code": "raw", "definition": `{"action_id":12}`}),
		item("role", "transition", map[string]string{"sys_table_id": "form.deal"}, map[string]string{"code": "role", "definition": `{"role_id":3}`}),
		item("array", "state-model", map[string]string{"sys_table_id": "form.deal"}, map[string]string{"definition": `[]`}),
		item("malformed", "directory", map[string]string{"sys_tablecategory_id": "category"}, map[string]string{"name": "m", "url": "crm:home?onClick=x"}),
		item("no_target", "directory", map[string]string{"sys_tablecategory_id": "category"}, map[string]string{"name": "n", "url": "https://example.invalid"}),
		item("page_ref", "directory", map[string]string{"sys_tablecategory_id": "category", "nav_page_id": "category"}, map[string]string{"name": "o", "url": "crm:home"}),
		item("flag", "directory", map[string]string{"sys_tablecategory_id": "category"}, map[string]string{"name": "z", "url": "crm:home", "nav_home": "Y"}),
		item("page", "page", nil, map[string]string{"page_key": "crm:home", "component_key": "crm:home", "props_schema": "{}", "isactive": "Y"}),
		item("nav_props", "directory", map[string]string{"sys_tablecategory_id": "category"}, map[string]string{"name": "q", "url": "crm:home", "nav_props": "{}"}),
	} {
		if err := plan(bad); err == nil {
			t.Fatalf("accepted %s", bad.Key)
		}
	}
}
