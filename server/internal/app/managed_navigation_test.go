package app

import (
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestManagedNavigationPlacement(t *testing.T) {
	for _, tc := range []struct {
		placement managedPlacement
		target    navigationTarget
	}{
		{managedPlacement{id: 5, portal: 9}, navigationTarget{Table: "sys_portal", Portal: "9"}},
		{managedPlacement{id: 5, report: 9}, reportTarget(9, false)},
		{managedPlacement{id: 5, view: "example", layout: 9}, navigationTarget{Table: "example", Layout: 9}},
	} {
		item := tc.placement.menuItem()
		if item["table"] != "managed:directory:5" || !reflect.DeepEqual(item["target"], tc.target) {
			t.Fatalf("item=%v", item)
		}
	}
}
func TestManagedNavigationInitialLayout(t *testing.T) {
	m := &Model{DefaultLayout: 1, Layouts: []Layout{{ID: 1}, {ID: 2, Defaults: map[string]any{"name": "bound"}}}}
	for _, raw := range []string{"2", "999", "-1", "invalid"} {
		_, q, err := initialListRequest(httptest.NewRequest("GET", "/?initial_layout="+raw, nil), m)
		if raw == "2" {
			if err != nil || q.Layout != 2 || q.Filter["name"] != "bound" {
				t.Fatalf("layout=%v err=%v", q, err)
			}
		} else if err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}

// H2/H10/H12/I1, X1, X2b: the CRM custom pages have no menu entry. CRM 首页 is
// the subsystem's own web link crm:home (crm package version 5), so it has no
// menu entry to highlight; 商机看板 is the list menu action on 商机
// (TestURLActionOpensPageTarget), and its directory in the CRM workspace
// package (version 5) is inactive. A category without an active directory is
// not in the menu.
func TestManagedPageMenus(t *testing.T) {
	c := newAPITest(t)
	var items []struct {
		Table, Category, Label, Subsystem string
		Module                            int64
		Target                            navigationTarget
	}
	c.json("GET", "/menu", nil, 200, &items)
	var module int64
	for _, item := range items {
		if item.Category == "工作空间" {
			t.Fatalf("the 工作空间 category has no active directory and must not be in the menu: %+v", item)
		}
		if item.Label == "商机看板" || item.Label == "CRM 首页" {
			t.Fatalf("retired menu entry is still listed: %+v", item)
		}
		if item.Subsystem == "客户关系" {
			module = item.Module
		}
	}
	if module == 0 {
		t.Fatal("the CRM module is not in the menu")
	}
	var nav struct {
		Modules []struct {
			ID    int64
			Home  navigationTarget `json:"home_target"`
			Menu  string           `json:"home_menu"`
			Style string           `json:"sidebar_style"`
		}
	}
	c.json("GET", "/b/navigation", nil, 200, &nav)
	for _, m := range nav.Modules {
		if m.ID == module {
			if m.Home.Kind != "page" || m.Home.PageKey != "crm:home" || m.Menu != "" || m.Style != "standard" {
				t.Fatal(m)
			}
			return
		}
	}
	t.Fatal("missing module", module)
}
