package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/testutil"
)

func TestPackageManifestInstall(t *testing.T) {
	ctx := context.Background()
	db := testutil.InstalledDB(t)
	tx, err := security.BeginPolicy(ctx, db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Installation requires a clean published baseline. Other API fixtures in
	// this package may leave pending cleanup in the shared test database.
	// Establish the baseline only inside this test's rollback transaction.
	if _, err = published.Publish(ctx, tx, nil, "package install fixture"); err != nil {
		t.Fatal(err)
	}
	subject, err := security.LoadSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	m := b.Manifest{Key: "g9.unit", Version: 1}
	add := func(key, kind string, values, refs map[string]string) {
		m.Items = append(m.Items, b.Item{Key: key, Type: kind, Phase: b.Phase(kind), Source: 1, Policy: "preserve", Values: values, Refs: refs})
	}
	add("sub", "subsystem", map[string]string{"name": "G9-S", "isactive": "Y"}, nil)
	add("cat", "category", map[string]string{"name": "G9-C", "isactive": "Y"}, map[string]string{"sys_subsystem_id": "sub"})
	add("form", "form", map[string]string{"name": "g9_samples", "mask": "AMDQ", "isactive": "Y", "description": "选项"}, map[string]string{"sys_tablecategory_id": "cat", "pk_column_id": "id", "sys_directory_id": "directory"})
	add("id", "field", map[string]string{"dbname": "ID", "name": "G9_SAMPLES.ID", "description": "主键", "coltype": "NUMBER(10)", "mask": "0010111111", "isactive": "Y", "obtainmanner": "pk"}, map[string]string{"sys_table_id": "form"})
	add("code", "field", map[string]string{"dbname": "CODE", "name": "G9_SAMPLES.CODE", "description": "编码", "coltype": "VARCHAR2(30)", "mask": "1111111111", "isactive": "Y"}, map[string]string{"sys_table_id": "form"})
	add("directory", "directory", map[string]string{"name": "G9-D", "description": "配置目录", "isactive": "Y"}, map[string]string{"sys_tablecategory_id": "cat", "sys_table_id": "form"})
	add("blue", "seed", map[string]string{"code": "blue"}, map[string]string{"form": "form"})
	add("reader", "group", nil, nil)
	add("access", "grant", map[string]string{"permission": "1"}, map[string]string{"group": "reader", "directory": "directory"})
	add("child", "report", map[string]string{"name": "G9 子模板", "reporttype": "S"}, map[string]string{"sys_table_id": "form"})
	add("parent", "report", map[string]string{"name": "G9 父模板", "reporttype": "O"}, map[string]string{"sys_table_id": "form"})
	file := []byte(`<jasperReport name="g9"><detail><band height="20"><subreport><reportElement width="80" height="20"/><subreportExpression>"key:child"</subreportExpression></subreport></band></detail></jasperReport>`)
	m.Items[len(m.Items)-1].File = &b.File{Name: "parent.jrxml", SHA256: b.Digest(file), Content: file}
	// A published queue is referenced by name; leases and counters remain local.
	var queue string
	if err = tx.QueryRow(ctx, "select name from xhsky_meta_runtime.sys_processqueue where isactive='Y' and sys_client_id in (0,$1) group by name having count(*)=1 order by name limit 1", subject.ClientID).Scan(&queue); err != nil {
		t.Fatal(err)
	}
	add("queue", "base-queue", map[string]string{"name": queue}, nil)
	add("pcat", "print-category", map[string]string{"name": "G9 分类", "isactive": "Y"}, nil)
	add("sheet", "print", map[string]string{"name": "G9 列表", "reporttype": "L", "ispublic": "Y", "isactive": "Y"}, map[string]string{"sys_table_id": "form", "re_cxtab_category_id": "pcat", "sys_processqueue_id": "queue"})
	m.Items[len(m.Items)-1].File = &b.File{Name: "sheet.jrxml", SHA256: b.Digest(file), Content: file}
	add("sheet-binding", "cross-print-binding", map[string]string{"template_kind": "cross", "use_kind": "list", "priority": "4", "is_default": "true", "isactive": "Y", "column_source": "published"}, map[string]string{"sys_table_id": "form", "template_id": "sheet"})
	var catalogName string
	if err = tx.QueryRow(ctx, `select d.name from sys_report_navigation n join sys_directory d on d.id=n.catalog_id`).Scan(&catalogName); err != nil {
		t.Fatal(err)
	}
	add("report-catalog", "base-directory", map[string]string{"name": catalogName}, nil)
	add("template-form", "base-form", map[string]string{"name": "re_v_cxtab"}, nil)
	add("category-form", "base-form", map[string]string{"name": "re_v_cxtab_category"}, nil)
	add("report-nav", "report-navigation", map[string]string{"source_key": "report.catalog", "template_use": "S", "category_mode": "directory", "sort_key": "name", "label_key": "name", "category_label": "分类", "isactive": "Y"}, map[string]string{"subsystem_id": "sub", "catalog_id": "report-catalog", "directory_id": "directory", "report_form_id": "template-form", "category_form_id": "category-form"})
	add("rule", "unique", map[string]string{"code": "g9_code", "fields": `["code"]`, "partition_keys": `[]`, "condition": `[]`, "error_field": "code", "message": "编码已存在"}, map[string]string{"sys_table_id": "form"})
	add("profile", "form-profile", map[string]string{"profile_key": "g9.creation", "enabled": "true", "display_defaults": `{"ownerid":{"displaywidth":41}}`}, map[string]string{"directory_parent_id": "cat"})
	m.Items[2].Refs["form_profile_id"] = "profile"
	add("tool-source", "base-form", map[string]string{"name": "sys_dw_tools"}, nil)
	for key, col := range map[string]string{"tool-title": "name", "tool-link": "sys_dw_link", "tool-icon": "sys_dw_img", "tool-active": "isactive", "tool-sort": "id"} {
		add(key, "base-field", map[string]string{"form": "sys_dw_tools", "dbname": col}, nil)
	}
	add("tools", "ui-binding", map[string]string{"component_key": "download-tools", "slot": "list-after", "priority": "40", "props": "{}", "isactive": "Y"},
		map[string]string{"sys_table_id": "form", "source_id": "tool-source", "title_id": "tool-title", "link_id": "tool-link", "icon_id": "tool-icon", "active_id": "tool-active", "sort_id": "tool-sort"})
	add("help-dir", "base-directory", map[string]string{"name": "WIKI"}, nil)
	add("help", "command-binding", map[string]string{"command_key": "WIKI", "label": "配置包帮助", "description": "本地使用帮助", "order_no": "1", "isactive": "Y"}, map[string]string{"directory_id": "help-dir"})
	var group int64
	if err = tx.QueryRow(ctx, "insert into xhsky_group(name,sys_client_id) values('g9', $1) returning id", subject.ClientID).Scan(&group); err != nil {
		t.Fatal(err)
	}
	attempt := func() (bool, error) {
		savepoint, e := tx.Begin(ctx)
		if e != nil {
			return false, e
		}
		defer savepoint.Rollback(ctx)
		p := packageInstall{ctx: ctx, tx: savepoint, subject: subject, manifest: m, bindings: map[string]int64{"reader": group}}
		changed, e := p.install()
		if e != nil {
			return false, e
		}
		return changed, savepoint.Commit(ctx)
	}
	m.Items[2].EnumKey = "code"
	validGroup := group
	if err = tx.QueryRow(ctx, "insert into xhsky_group(name,sys_client_id) values('g9 foreign',$1) returning id", subject.ClientID+1000000).Scan(&group); err != nil {
		t.Fatal(err)
	}
	if _, err = attempt(); err == nil || !strings.Contains(err.Error(), "属于其他租户") {
		t.Fatalf("expected late mapping failure, got %v", err)
	}
	var exists bool
	if err = tx.QueryRow(ctx, "select to_regclass('public.g9_samples') is not null or exists(select from xhsky_package_item where package_key='g9.unit')").Scan(&exists); err != nil || exists {
		t.Fatal(exists, err)
	}
	group = validGroup
	if installed, e := attempt(); e != nil || !installed {
		t.Fatal(installed, e)
	}
	if installed, e := attempt(); e != nil || installed {
		t.Fatal(installed, e)
	}
	if _, err = tx.Exec(ctx, "update g9_samples set code='edited'"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "insert into g9_samples(code,sys_client_id) values('private',$1)", subject.ClientID); err != nil {
		t.Fatal(err)
	}
	m.Version = 2
	m.Items[2].Values["description"] = "新版"
	for _, item := range m.Items {
		if item.Key == "blue" {
			item.Values["code"] = "v2"
		}
	}
	if installed, e := attempt(); e != nil || !installed {
		t.Fatal(installed, e)
	}
	var codes []string
	if err = tx.QueryRow(ctx, "select array_agg(code::text order by code) from g9_samples").Scan(&codes); err != nil || strings.Join(codes, ",") != "edited,private" {
		t.Fatal(codes, err)
	}
	var desc string
	if err = tx.QueryRow(ctx, "select description from xhsky_meta_runtime.sys_table where name='g9_samples'").Scan(&desc); err != nil || desc != "新版" {
		t.Fatal(desc, err)
	}
	// Capture from the published catalog and turn the target subreport ID back into a portable key.
	var ids map[string]int64
	if err = tx.QueryRow(ctx, "select jsonb_object_agg(stable_key,local_id) from xhsky_package_item where package_key=$1", m.Key).Scan(&ids); err != nil {
		t.Fatal(err)
	}
	var localFile []byte
	if err = tx.QueryRow(ctx, "select content from xhsky_meta_runtime.bc_report_file where report_id=$1", ids["parent"]).Scan(&localFile); err != nil || !strings.Contains(string(localFile), fmt.Sprintf(`"t%d"`, ids["child"])) {
		t.Fatal(string(localFile), err)
	}
	reqCtx := context.WithValue(context.WithValue(ctx, transactionKey{}, security.DB(tx)), userKey, identity{ID: subject.UserID})
	r := httptest.NewRequestWithContext(reqCtx, "GET", "/api/b/packages", nil)
	var captured b.Manifest
	raw, _ := json.Marshal(m)
	if err = json.Unmarshal(raw, &captured); err != nil {
		t.Fatal(err)
	}
	sources := map[string]int64{}
	for _, it := range captured.Items {
		if b.Kinds[it.Type].Table != "" {
			sources[it.Key] = ids[it.Key]
		}
	}
	a := App{}
	if err = a.capturePackage(r, &captured, sources, subject); err != nil {
		t.Fatal(err)
	}
	for _, it := range captured.Items {
		if it.Key == "form" && it.Refs["form_profile_id"] != "profile" || it.Key == "profile" && it.Refs["directory_parent_id"] != "cat" {
			t.Fatal("missing portable profile link", it)
		}
		if it.Key == "tools" && (it.Refs["link_id"] == "" || it.Values["props"] != "{}") || it.Key == "help" && it.Refs["directory_id"] == "" {
			t.Fatal("missing portable binding references", it)
		}
		if it.Key == "sheet-binding" && (it.Refs["template_id"] != "sheet" || it.Refs["sys_table_id"] != "form") {
			t.Fatal("missing portable print binding", it)
		}
		if it.Key == "report-nav" && (it.Refs["subsystem_id"] != "sub" || it.Refs["directory_id"] != "directory" || it.Refs["catalog_id"] == "") {
			t.Fatal("missing portable report navigation", it)
		}
		if it.Key == "parent" || it.Key == "sheet" {
			asset := it.File
			if asset == nil || asset.SHA256 != b.Digest(file) || string(asset.Content) != string(file) {
				t.Fatal(it.Key, asset)
			}
		}
	}
	// Only explicit enum literals can leave the source. The live edited seed and
	// the independently created private row are both absent.
	raw, _ = json.Marshal(captured)
	if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "edited") {
		t.Fatal("export contained runtime data")
	}
	download := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(reqCtx, http.MethodGet, "/api/b/packages?key=g9.unit&version=2&published=1&download=1", nil)
	if err = a.packageManifest(download, request); err != nil {
		t.Fatal(err)
	}
	var envelope struct{ Format, Content, SHA256 string }
	if err = json.Unmarshal(download.Body.Bytes(), &envelope); err != nil || envelope.Format != "xhsky-package-v1" || envelope.SHA256 != b.Digest([]byte(envelope.Content)) {
		t.Fatal(err, envelope.Format)
	}
	raw, _ = json.Marshal(map[string]any{"manifest": m})
	request = httptest.NewRequestWithContext(reqCtx, http.MethodPost, "/api/b/packages/save", bytes.NewReader(raw))
	request.SetPathValue("operation", "save")
	request.Header.Set("Content-Type", "application/json")
	if err = a.packageManifest(httptest.NewRecorder(), request); err == nil || !strings.Contains(err.Error(), "不可修改") {
		t.Fatal(err)
	}
	drift, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = drift.Exec(ctx, `delete from sys_package_manifest where package_key=$1 and version=1`, m.Key); err != nil {
		t.Fatal(err)
	}
	if _, err = published.Publish(ctx, drift, nil, "G9 immutability"); err == nil || !strings.Contains(err.Error(), "不可更改或删除") {
		t.Fatal(err)
	}
	if err = drift.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	m.Version++
	m.Items[1].Depends = []string{"missing"}
	if _, err = tx.Exec(ctx, "insert into sys_package_manifest(sys_client_id,package_key,version,manifest) values($1,$2,$3,$4)", subject.ClientID, m.Key, m.Version, m); err != nil {
		t.Fatal(err)
	}
	_, err = published.Publish(ctx, tx, nil, "G9 test")
	var invalid *published.ValidationError
	if !errors.As(err, &invalid) || !strings.Contains(err.Error(), "missing") {
		t.Fatal(err)
	}
}
