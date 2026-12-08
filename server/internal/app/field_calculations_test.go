package app

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
)

func TestG4DraftPublication(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	var form, field int64
	if err := c.db.QueryRow(context.Background(), `select t.id,c.id from sys_table t join sys_column c on c.sys_table_id=t.id
        where lower(t.name)='sys_listuiconf' and lower(c.dbname)='pagesize'`).Scan(&form, &field); err != nil {
		t.Fatal(err)
	}
	paramURL, fieldURL := fmt.Sprintf("/forms/%d/parameters", form), fmt.Sprintf("/fields/%d/calculation", field)
	var params, calcs []calculationDraft
	c.json("PUT", paramURL, calculationDraft{Code: "default_size", Definition: json.RawMessage(`{"type":"N","value":"20"}`)}, 200, nil)
	c.json("GET", paramURL, nil, 200, &params)
	if len(params) != 1 || params[0].Code != "default_size" {
		t.Fatal(params)
	}
	c.json("PUT", fieldURL, calculationDraft{Definition: json.RawMessage(`{"mode":"formula","expression":"param.default_size + 2","timing":"save"}`)}, 200, nil)
	c.json("GET", fieldURL, nil, 200, &calcs)
	if len(calcs) != 1 || calcs[0].Version == "" {
		t.Fatal(calcs)
	}
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	// A draft edit cannot affect writes until successfully published.
	calcs[0].Definition = json.RawMessage(`{"mode":"formula","expression":"pagesize * 2","timing":"save"}`)
	c.json("PUT", fieldURL, calcs[0], 200, nil)
	c.json("PUT", fieldURL, calcs[0], 409, nil)
	c.json("POST", "/b/publish", map[string]any{}, 422, nil)
	values := config("G4 test")
	c.json("POST", "/data/sys_listuiconf", values, 422, nil)
	delete(values, "pagesize")
	id := c.create("sys_listuiconf", values)
	var size int
	if err := c.db.QueryRow(context.Background(), "select pagesize from sys_listuiconf where id=$1", id).Scan(&size); err != nil || size != 22 {
		t.Fatal(size, err)
	}
	c.json("GET", fieldURL, nil, 200, &calcs)
	c.json("DELETE", fieldURL, calcs[0], 200, nil)
	c.json("DELETE", paramURL, params[0], 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	c.json("PATCH", "/data/sys_listuiconf/"+id, map[string]int{"pagesize": 31}, 200, nil)
	execSQL(t, c, "delete from b_security_admin where user_id=1")
	t.Cleanup(func() { execSQL(t, c, "insert into b_security_admin(user_id) values(1) on conflict do nothing") })
	c.json("GET", fieldURL, nil, 403, nil)
	c.json("PUT", paramURL, params[0], 403, nil)
}

// A logical editor and the real form share the same versioned draft instead
// of installing competing rules on rows written through the two entry points.
func TestG4LogicalDraftUsesStoredField(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	var logical, base, logicalCol, baseCol int64
	err := c.db.QueryRow(context.Background(), `select v.id,b.id,vc.id,bc.id
	from sys_table v join sys_table b on b.id=v.realtable_id
	join sys_column vc on vc.sys_table_id=v.id and vc.isactive='Y'
	join sys_column bc on bc.sys_table_id=b.id and lower(bc.dbname)=lower(vc.dbname) and bc.isactive='Y'
	where lower(v.name)='sys_v_param' and lower(vc.dbname)='description'`).Scan(&logical, &base, &logicalCol, &baseCol)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		route         string
		alias, stored int64
		draft         calculationDraft
	}{
		{"/fields/%d/calculation", logicalCol, baseCol, calculationDraft{Definition: json.RawMessage(`{"mode":"formula","expression":"name","timing":"save"}`)}},
		{"/forms/%d/parameters", logical, base, calculationDraft{Code: "g4_alias_threshold", Definition: json.RawMessage(`{"type":"N","value":"10"}`)}},
	} {
		c.json("PUT", fmt.Sprintf(item.route, item.alias), item.draft, 200, nil)
		var ds []calculationDraft
		c.json("GET", fmt.Sprintf(item.route, item.stored), nil, 200, &ds)
		if len(ds) != 1 || ds[0].Version == "" {
			t.Fatal(ds)
		}
		c.json("DELETE", fmt.Sprintf(item.route, item.alias), ds[0], 200, nil)
		c.json("GET", fmt.Sprintf(item.route, item.stored), nil, 200, &ds)
		if len(ds) != 0 {
			t.Fatal(ds)
		}
	}
}
