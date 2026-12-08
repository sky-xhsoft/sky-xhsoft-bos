package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestRichtextSanitize(t *testing.T) {
	id := strings.Repeat("a", 32)
	safe := `<h2>标题</h2><p style="color: red; text-align: center"><strong>粗体</strong><em>斜体</em><u>下划线</u><s>删除</s></p>` +
		`<ul><li>列表</li></ul><blockquote>引用</blockquote><table><tbody><tr><td colspan="2">表格</td></tr></tbody></table>` +
		`<pre><code>&lt;script&gt;代码</code></pre><a href="mailto:a@example.com">邮件</a><img src="/api/files/` + id + `">`
	got := sanitizeRichtext(safe)
	for _, keep := range []string{"<h2>", "<strong>", "<em>", "<u>", "<s>", "color: red", "text-align: center",
		"<table>", "<pre>", "&lt;script&gt;", "mailto:", "/api/files/" + id} {
		if !strings.Contains(got, keep) {
			t.Errorf("lost %s: %s", keep, got)
		}
	}
	bad := `<p>安全</p><script>alert(1)</script><style>body{display:none}</style><iframe src="https://example.com">bad</iframe>` +
		`<img src="x" onerror="alert(1)"><a href="java&#x73;cript:alert(1)" onclick="bad()">链接</a><p style="position:fixed;background-image:url(javascript:x)">文本</p>`
	got = sanitizeRichtext(bad)
	for _, remove := range []string{"<script", "<style", "<iframe", "onerror", "onclick", "javascript:", "position:", "background-image", `src="x"`} {
		if strings.Contains(got, remove) {
			t.Errorf("retained %s: %s", remove, got)
		}
	}
	for _, href := range []string{"https://example.com/a", "http://example.com/a", "mailto:a@b.com", "/api/files/" + id} {
		if !strings.Contains(sanitizeRichtext(`<a href="`+href+`">链接</a>`), `href=`) {
			t.Errorf("lost href: %s", href)
		}
	}
	for _, src := range []string{"//evil.test/a", "/other", "/api/files/x", "mailto:a@b.com", "javascript:x",
		"data:image/png;base64,AAAA", "https://user:pass@example.com/a"} {
		if strings.Contains(sanitizeRichtext(`<p>文本</p><img src="`+src+`">`), "src=") {
			t.Errorf("unsafe image: %s", src)
		}
	}
	for _, value := range []string{"", " ", "<p><br></p>", "<p>&nbsp;</p>", "<script>x</script>"} {
		if got := sanitizeRichtext(value); got != "" {
			t.Errorf("not empty: %q", got)
		}
	}
	field := Field{Label: "内容", Type: "text", DisplayType: "richtext", MaxLength: 8, Required: true}
	if got, err := validateType(field, `<p>中</p><script>`+strings.Repeat("x", 100)+`</script>`); err != nil || got != "<p>中</p>" {
		t.Fatal(got, err)
	}
	if _, err := validateType(field, "<p>中文</p>"); err == nil {
		t.Fatal("length not checked after sanitize")
	}
	if _, err := validateType(field, "<p><br></p>"); err == nil || !strings.Contains(err.Error(), "为必填项") {
		t.Fatal(err)
	}
}

func TestXMLDisplayValidation(t *testing.T) {
	field := Field{Label: "内容", Type: "text", DisplayType: "xml"}
	for _, value := range []string{"", " ", "<r/>", `<?xml version="1.0"?><r><a>中文 &amp; 乙</a></r>`,
		`<!--注释--><r><![CDATA[ <b>& ]]></r>`, `<r xmlns:x="urn:x" x:a="1"><x:a/></r>`, `<r xml:space="preserve">  <a/> </r>`,
	} {
		got, err := validateType(field, value)
		if err != nil || got != value {
			t.Errorf("valid %q: %v %v", value, got, err)
		}
	}
	for _, value := range []string{"<r>", "<r>\n<a></r>", "<a/><b/>", "text", "<a/>text", `<r a="1" a="2"/>`,
		`<r xmlns:x="urn:x" xmlns:y="urn:x" x:a="1" y:a="2"/>`, "<!DOCTYPE r><r/>", "<r>&unknown;</r>",
		"<x:r/>", `<r x:a="1"/>`, `<r xmlns:xml="urn:evil"/>`, "<r/><?xml version=\"1.0\"?>",
	} {
		_, err := validateType(field, value)
		if err == nil || !strings.Contains(err.Error(), "行第") {
			t.Errorf("invalid %q: %v", value, err)
		}
	}
	if err := xmlDisplayError("<r>\n<a></r>"); err == nil || !strings.Contains(err.Error(), "第2行") {
		t.Fatal(err)
	}
}

func TestEditorsSave(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var columnID int64
	var displayType, nullable *string
	if err := c.db.QueryRow(ctx, `select id,displaytype,nullable from sys_column where sys_table_id=10005 and dbname='COMMENTS'`).
		Scan(&columnID, &displayType, &nullable); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := c.db.Exec(ctx, "update sys_column set displaytype=$1,nullable=$2 where id=$3", displayType, nullable, columnID)
		if err != nil {
			t.Error(err)
		}
	})
	c.json("PATCH", fmt.Sprintf("/data/sys_column/%d", columnID), map[string]any{"displaytype": "richtext"}, 200, nil)
	id := c.create("sys_limitvalue_group", map[string]any{"name": "CX3富文本保存",
		"comments": `<p>安全<strong>格式</strong></p><script>alert(1)</script><img src=x onerror=alert(1)>`})
	var row map[string]any
	c.json("GET", "/data/sys_limitvalue_group/"+id, nil, 200, &row)
	html := str(row["comments"])
	if !strings.Contains(html, "<strong>格式</strong>") || strings.Contains(html, "onerror") || strings.Contains(html, "<script") {
		t.Fatal(html)
	}
	c.json("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": `<p>图</p><img src="/api/files/` + randomFileID() + `">`}, 422, nil)
	c.json("PATCH", fmt.Sprintf("/data/sys_column/%d", columnID), map[string]any{"displaytype": "xml"}, 200, nil)
	c.json("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": "<r>\n<a></r>"}, 422, nil)
	c.json("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": "<r><a>内容</a></r>"}, 200, nil)
	for _, value := range []any{"", nil} {
		c.json("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": value}, 200, nil)
	}
	if _, err := c.db.Exec(ctx, "update sys_column set nullable='N' where id=$1", columnID); err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{"", nil, " "} {
		response := c.send("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"comments": value})
		if response.Code != 422 || !strings.Contains(response.Body.String(), "为必填项") {
			t.Fatal(response.Code, response.Body)
		}
	}
}

func TestRichtextCleanupReferences(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	image := cleanupTestFile(t, tx, "48 hours")
	link := cleanupTestFile(t, tx, "48 hours")
	unused := cleanupTestFile(t, tx, "48 hours")
	logical := cleanupTestFile(t, tx, "48 hours")
	exec(`update sys_column set displaytype='richtext',isactive='N' where sys_table_id=10005 and dbname='COMMENTS'`)
	exec(`insert into sys_limitvalue_group(name,comments,isactive) values('CX3隐藏富文本',$1,'N')`,
		`<p><img src="/api/files/`+image+`"><a href='/api/files/`+link+`'>链接</a></p>`)
	exec(`update sys_column set displaytype='richtext' where sys_table_id=971200 and dbname='NAME'`)
	exec(`insert into q4_test_tree_node(name,region) values($1,'WEST')`, `<img src="/api/files/`+logical+`">`)
	// A longer id sharing the prefix must not protect a different file.
	exec(`insert into sys_limitvalue_group(name,comments) values('CX3边界',$1)`, `<img src="/api/files/`+unused+`a">`)
	publishTestMetadata(t, tx)
	n, _, err := cleanupImages(ctx, tx)
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	for _, id := range []string{image, link, unused, logical} {
		var exists bool
		if err := tx.QueryRow(ctx, "select exists(select 1 from xhsky_upload_file where id=$1)", id).Scan(&exists); err != nil || exists != (id != unused) {
			t.Fatal(id, exists, err)
		}
	}
}

func TestEditorsCContentGate(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	setDisplay := func(display string) {
		t.Helper()
		_, err := tx.Exec(ctx, `update sys_column set displaytype=$1 where dbname='DESCRIPTION'
   and sys_table_id=(select id from sys_table where name='SYS_PROCESS')`, display)
		if err != nil {
			t.Fatal(err)
		}
	}
	sub, err := taskSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	setDisplay("richtext")
	publishTestMetadata(t, tx)
	values := map[string]any{"description": `<p>安全</p><script>alert(1)</script>`}
	if err := c.app.systemResolveReferences(ctx, tx, sub, "sys_process", 0, values); err != nil {
		t.Fatal(err)
	}
	if values["description"] != "<p>安全</p>" {
		t.Fatal(values)
	}
	values["description"] = `<p>图</p><img src="/api/files/` + randomFileID() + `">`
	if err := c.app.systemResolveReferences(ctx, tx, sub, "sys_process", 0, values); err == nil {
		t.Fatal("expired richtext file accepted")
	}
	setDisplay("xml")
	publishTestMetadata(t, tx)
	values["description"] = "<a/><b/>"
	if err := c.app.systemResolveReferences(ctx, tx, sub, "sys_process", 0, values); err == nil {
		t.Fatal("invalid C XML accepted")
	}
}
