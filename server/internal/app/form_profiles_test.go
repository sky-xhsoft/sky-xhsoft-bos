package app

import (
	"context"
	"testing"
)

func TestFormCapabilitiesAndCreationProfile(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	t.Cleanup(func() { publishMetadata(t, c) })
	ctx := context.Background()
	path := "/forms/10101/system-capabilities"
	var settings struct {
		Role struct {
			Key        string
			RelationID int64  `json:"relation_id"`
			Minimum    string `json:"minimum_access"`
		}
		Profiles []formProfile
	}
	c.json("GET", path, nil, 200, &settings)
	if settings.Role.Key != "catalog.table_sql" || settings.Role.RelationID != 3 || settings.Role.Minimum == "" || len(settings.Profiles) == 0 {
		t.Fatalf("unexpected settings: %+v", settings)
	}
	const key = "f501_creation"
	t.Cleanup(func() { execSQL(t, c, "delete from sys_form_profile where profile_key=$1", key) })
	var saved struct{ ID int64 }
	profile := map[string]any{"profile_key": key, "display_defaults": map[string]any{"ownerid": map[string]any{"mask": "1111111111"}}, "enabled": true}
	c.json("PUT", path, profile, 422, nil)
	profile["display_defaults"] = map[string]any{"ownerid": map[string]any{"description": "登记人员", "displaywidth": 34}}
	profile["directory_parent_id"] = 100
	c.json("PUT", path, profile, 200, &saved)
	if saved.ID <= 0 {
		t.Fatal(saved)
	}
	c.json("PUT", path, profile, 409, nil)
	body := map[string]any{"name": "f501_form", "description": "登记", "sys_tablecategory_id": 110000, "mask": "AMDQ", "form_profile_id": saved.ID}
	c.json("POST", "/data/sys_table", body, 422, nil)
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}, 200, nil)
	var model Model
	c.json("GET", "/meta/sys_table", nil, 200, &model)
	f := model.field("form_profile_id")
	if f == nil || f.ProfileChoices == nil || len(*f.ProfileChoices) < 2 {
		t.Fatal("missing published template choices", f)
	}
	id := c.create("sys_table", body)
	var match bool
	err := c.db.QueryRow(ctx, `select c.description='登记人员' and c.displaywidth=34 and c.modifiable='N' and c.obtainmanner='operate'
  and d.sys_tablecategory_id=100 and exists(select from b_groupperm where sys_directory_id=d.id and group_id=1 and permission=31)
  and (select count(*)=2 from sys_column where sys_table_id=t.id and lower(dbname) in ('sys_client_id','sys_org_id'))
  from sys_table t join sys_column c on c.sys_table_id=t.id and lower(c.dbname)='ownerid'
  join sys_directory d on d.id=t.sys_directory_id where t.id=$1`, id).Scan(&match)
	if err != nil || !match {
		t.Fatal("profile or creation constraints", match, err)
	}
	// A broken role in the draft cannot reopen the ordinary writer. Existing
	// published configuration continues serving the same metadata after failure.
	execSQL(t, c, "update sys_form_role set enabled=false where sys_table_id=10101")
	t.Cleanup(func() { execSQL(t, c, "update sys_form_role set enabled=true where sys_table_id=10101") })
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}, 422, nil)
	c.json("GET", "/meta/sys_tablesql", nil, 200, &model)
	if !model.InitializeEmpty {
		t.Fatal("rejected draft replaced the table SQL workspace")
	}
}
