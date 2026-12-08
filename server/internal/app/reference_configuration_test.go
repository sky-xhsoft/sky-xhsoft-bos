package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"testing"

	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/testutil"
)

func TestReference_LabelConfiguration(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := t.Context()

	var dk *int64
	var configured *bool
	err := c.db.QueryRow(ctx, "select dk_column_id,reference_label_configured from sys_table where id=10010").Scan(&dk, &configured)
	if err != nil {
		t.Fatal(err)
	}
	// Restore the original field bindings and identities after the test.
	type binding struct {
		id, field, position int64
	}
	rows, err := c.db.Query(ctx, "select id,sys_column_id,position from sys_reference_label_field where sys_table_id=10010")
	if err != nil {
		t.Fatal(err)
	}
	var saved []binding
	for rows.Next() {
		var b binding
		if err = rows.Scan(&b.id, &b.field, &b.position); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		saved = append(saved, b)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_reference_label_field where sys_table_id=10010")
		execSQL(t, c, "update sys_table set dk_column_id=$1,reference_label_configured=$2 where id=10010", dk, configured)
		for _, b := range saved {
			execSQL(t, c, "insert into sys_reference_label_field(id,sys_table_id,sys_column_id,position) values($1,10010,$2,$3)", b.id, b.field, b.position)
		}
		publishMetadata(t, c)
	})
	execSQL(t, c, "update sys_table set dk_column_id=null where id=10010")
	publishMetadata(t, c)

	const settingsPath = "/forms/10010/reference-labels"
	const refPath = "/references/10010?id=10010"
	var settings struct {
		Version string
	}
	label := func(path string) string {
		t.Helper()
		var refs []Ref
		c.json("GET", path, nil, 200, &refs)
		if len(refs) != 1 {
			t.Fatalf("expected one reference: %v", refs)
		}
		return refs[0].Label
	}
	previous := label(refPath)
	var name, description int64
	err = c.db.QueryRow(ctx, `select max(id) filter(where dbname='NAME'),max(id) filter(where dbname='DESCRIPTION')
		from sys_column where sys_table_id=10010 and isactive='Y'`).Scan(&name, &description)
	if err != nil {
		t.Fatal(err)
	}
	c.json("GET", settingsPath, nil, 200, &settings)
	put := func(fields []int64, version string, status int) {
		t.Helper()
		c.json("PUT", settingsPath, map[string]any{"configured": true, "fields": fields, "version": version}, status, nil)
	}
	put([]int64{name, name}, settings.Version, 422)
	put([]int64{name, description}, settings.Version, 200)
	put([]int64{description}, settings.Version, 409)
	if got := label(refPath); got != previous {
		t.Fatalf("draft changed runtime label: %q", got)
	}
	publishMetadata(t, c)
	var expected string
	if err = c.db.QueryRow(ctx, "select name from sys_table where id=10010").Scan(&expected); err != nil {
		t.Fatal(err)
	}
	if got := label(refPath); got != expected {
		t.Fatalf("ordered label = %q, want %q", got, expected)
	}
	var refs []Ref
	c.json("GET", "/references/10010?ids=10010,10003&q="+url.QueryEscape(expected), nil, 200, &refs)
	if len(refs) != 1 || refs[0].ID != 10010 || refs[0].Label != expected {
		t.Fatalf("search and exact-ID batch: %v", refs)
	}
	for _, params := range []string{"source_table=sys_column&source_field=sys_table_id", "reference_labels=1"} {
		var picker struct{ Rows []map[string]any }
		c.json("GET", "/data/sys_table?"+params+"&filter="+url.QueryEscape(`{"id":10010}`), nil, 200, &picker)
		if len(picker.Rows) != 1 || picker.Rows[0]["_reference_label"] != expected {
			t.Fatalf("picker differs from lookup: %v", picker)
		}
	}
	c.json("GET", settingsPath, nil, 200, &settings)
	put([]int64{}, settings.Version, 200)
	publishMetadata(t, c)
	if got := label(refPath); got != "10010" {
		t.Fatalf("explicitly empty fallback = %q", got)
	}
}

func TestReference_PhaseSourceScope(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	execSQL(t, c, `
		insert into sys_org(id,sys_client_id,name) values(909509,1,'F503 other organization');
		insert into au_process(id,name,sys_table_id) values(909503,'F503 workflow',130013);
		insert into au_phase(id,au_process_id,name,orderno,permit_num) values(909504,909503,'F503 phase',1,1);
		insert into au_phaseinstance(id,au_process_id,au_phase_id,state)
		  values(909505,909503,909504,'W'),(909506,909503,909504,'W');
		insert into au_pi_user(id,sys_client_id,sys_org_id,au_pi_id,sys_user_id,state)
		  values(909507,1,1,909505,1,'W'),(909508,2,0,909506,1,'W')`)
	t.Cleanup(func() {
		execSQL(t, c, "delete from au_pi_user where id in (909507,909508); delete from au_phaseinstance where id in (909505,909506); delete from au_phase where id=909504; delete from au_process where id=909503; delete from sys_org where id=909509")
		publishMetadata(t, c)
	})
	publishMetadata(t, c)
	const path = "/references/12537?ids=909505,909506"
	var refs []Ref
	c.json("GET", path, nil, 200, &refs)
	if len(refs) != 0 {
		t.Fatal("phase source opened without a field context", refs)
	}
	const source = "&source_table=au_pi_user&source_field=au_pi_id"
	c.json("GET", path+"&source_table=sys_column&source_field=sys_table_id", nil, 403, nil)
	c.json("GET", path+source+"&source_id=909508", nil, 403, nil)
	c.json("GET", path+source+"&source_id=909507&q=F503", nil, 200, &refs)
	if len(refs) != 1 || refs[0].ID != 909505 || refs[0].Label != "F503 phase · 909505" {
		t.Fatal("phase lookup failed current-tenant authorization", refs)
	}
	var opinion map[string]any
	c.json("GET", "/data/au_pi_user/909507", nil, 200, &opinion)
	if opinion["au_pi_id_label"] != "F503 phase · 909505" {
		t.Fatal("historical phase label differs from candidate label", opinion)
	}
	execSQL(t, c, "update au_pi_user set sys_client_id=1,sys_org_id=909509 where id=909508")
	c.json("GET", path+source+"&source_id=909508", nil, 403, nil)
	execSQL(t, c, "delete from au_pi_user where id=909507")
	c.json("GET", path+source, nil, 200, &refs)
	if len(refs) != 0 {
		t.Fatal("removed opinion still grants phase access", refs)
	}
}

func TestReference_GradeSourceDraft(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	var field int64
	if err := c.db.QueryRow(t.Context(), "select id from sys_column where reference_source_key='grade.columns'").Scan(&field); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/fields/%d/reference-source", field)
	var state referenceSourceSettings
	c.json("GET", path, nil, 200, &state)
	if state.Key != "grade.columns" || state.Target != 10003 || state.Parent == 0 {
		t.Fatal("legacy grade binding was not mapped", state)
	}
	bad := state
	bad.Parent = field
	c.json("PUT", path, bad, 422, nil)
	c.json("PUT", path, state, 200, nil)
	c.json("PUT", path, state, 409, nil)
	var refs []Ref
	c.json("GET", "/references/18033?parent_id=10010", nil, 200, &refs)
	if len(refs) == 0 {
		t.Fatal("legacy parent picker returned no fields")
	}
	c.json("GET", "/references/18033?source_table=sys_column&source_field=sys_table_id", nil, 403, nil)
}

func TestReference_StablePackage(t *testing.T) {
	ctx := t.Context()
	db := testutil.InstalledDB(t)
	tx, err := security.BeginPolicy(ctx, db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = published.Publish(ctx, tx, nil, "reference package fixture"); err != nil {
		t.Fatal(err)
	}
	subject, err := security.LoadSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	manifest := b.Manifest{Key: "f503.references", Version: 1}
	add := func(key, kind string, values, refs map[string]string) {
		manifest.Items = append(manifest.Items, b.Item{Key: key, Type: kind, Phase: b.Phase(kind), Source: 1, Policy: "preserve", Values: values, Refs: refs})
	}
	add("sub", "subsystem", map[string]string{"name": "F503", "isactive": "Y"}, nil)
	add("category", "category", map[string]string{"name": "F503", "isactive": "Y"}, map[string]string{"sys_subsystem_id": "sub"})
	add("form", "form", map[string]string{"name": "f503_package", "isactive": "Y", "mask": "Q", "reference_label_configured": "true"},
		map[string]string{"sys_tablecategory_id": "category", "pk_column_id": "id", "sys_directory_id": "dir"})
	add("dir", "directory", map[string]string{"name": "F503 directory", "isactive": "Y"}, map[string]string{"sys_tablecategory_id": "category", "sys_table_id": "form"})
	add("id", "field", map[string]string{"dbname": "ID", "description": "主键", "coltype": "NUMBER(10)", "mask": "0010111111", "isactive": "Y", "obtainmanner": "pk"}, map[string]string{"sys_table_id": "form"})
	add("target", "base-form", map[string]string{"name": "sys_table"}, nil)
	add("source", "field", map[string]string{"dbname": "GRADE_TABLE", "description": "表", "coltype": "NUMBER(10)", "mask": "0010111111", "isactive": "Y", "reference_source_key": "grade.tables"},
		map[string]string{"sys_table_id": "form", "reference_target_table_id": "target"})
	add("label", "reference-label", map[string]string{"position": "1"}, map[string]string{"sys_table_id": "form", "sys_column_id": "source"})
	install := packageInstall{ctx: ctx, tx: tx, subject: subject, manifest: manifest}
	if changed, err := install.install(); err != nil || !changed {
		t.Fatal(changed, err)
	}
	formID, sourceID := install.records["form"].id, install.records["source"].id
	var fieldID int64
	err = tx.QueryRow(ctx, `select l.sys_column_id from xhsky_meta_runtime.sys_reference_label_field l
		join xhsky_meta_runtime.sys_column c on c.id=l.sys_column_id
		where l.sys_table_id=$1 and c.reference_source_key='grade.tables' and c.reference_target_table_id=$2`,
		formID, install.records["target"].id).Scan(&fieldID)
	if err != nil || fieldID != sourceID {
		t.Fatal("portable binding did not resolve to the installed field", fieldID, err)
	}
	selected := map[string]int64{}
	for _, it := range manifest.Items {
		if b.Kinds[it.Type].Table != "" {
			selected[it.Key] = install.records[it.Key].id
		}
	}
	rctx := context.WithValue(context.WithValue(ctx, transactionKey{}, security.DB(tx)), userKey, identity{ID: subject.UserID})
	req := httptest.NewRequestWithContext(rctx, "GET", "/api/b/packages", nil)
	if err = (&App{}).capturePackage(req, &manifest, selected, subject); err != nil {
		t.Fatal(err)
	}
	items := map[string]b.Item{}
	for _, it := range manifest.Items {
		items[it.Key] = it
	}
	label, source := items["label"], items["source"]
	target := items[source.Refs["reference_target_table_id"]]
	if label.Refs["sys_table_id"] != "form" || label.Refs["sys_column_id"] != "source" ||
		target.Type != "base-form" || target.Values["name"] != "sys_table" {
		t.Fatal("missing portable reference links", label, source, target)
	}
}

func TestReference_HiddenDK(t *testing.T) {
	m := &Model{DK: "name", referenceLabels: []string{"description"}, Fields: []Field{
		{Key: "description", Physical: true, Expr: "description", Mask: "1111111111"},
	}}
	if label := safeReferenceLabel(m); label != "id::text" {
		t.Fatal("hidden DK must suppress alternate labels", label)
	}
	m.Fields = append(m.Fields, Field{Key: "name", Physical: true, Mask: "0000000000"})
	if label := safeReferenceLabel(m); label != `coalesce(nullif("description"::text,''),id::text)` {
		t.Fatal("legacy disabled DK may use readable fallback", label)
	}
}
