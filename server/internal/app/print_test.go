package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

const printTestXML = `<jasperReport name="BC"><queryString>delete from sys_table</queryString><field name="NAME"/>
<detail>
<band height="20">
<textField>
<reportElement x="0" y="0" width="500" height="20"/>
<textFieldExpression>$F{NAME}</textFieldExpression>
</textField>
</band>
</detail>
</jasperReport>`

func TestReportLifecycle(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	name := fmt.Sprintf("BC-%d", time.Now().UnixNano())
	// Preferences restored independently of unrelated user options.
	var previous []struct {
		Name, Value string
		Version     int64
	}
	rows, err := c.db.Query(ctx, "select name,value,version from ad_user_pref where sys_user_id=1 and module='sys_table.print' and name in ('template','format')")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var p struct {
			Name, Value string
			Version     int64
		}
		if err = rows.Scan(&p.Name, &p.Value, &p.Version); err != nil {
			t.Fatal(err)
		}
		previous = append(previous, p)
	}
	rows.Close()
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from ad_user_pref where sys_user_id=1 and module='sys_table.print' and name in ('template','format')")
		for _, p := range previous {
			_, _ = c.db.Exec(ctx, "insert into ad_user_pref(sys_user_id,module,name,value,version) values(1,'sys_table.print',$1,$2,$3)", p.Name, p.Value, p.Version)
		}
	})
	c.json("DELETE", "/bc/print/sys_table/preference", nil, 200, nil)
	id := c.create("re_report", map[string]any{"name": name, "sys_table_id": "10010", "reporttype": "O", "isactive": "Y"})
	id2 := c.create("re_report", map[string]any{"name": name + "-list", "sys_table_id": "10010", "reporttype": "L", "isactive": "Y"})
	id3 := c.create("re_report", map[string]any{"name": name + "-z-object", "sys_table_id": "10010", "reporttype": "O", "isactive": "Y"})
	var choices struct{ Default string }
	c.json("GET", "/bc/print/sys_table/templates", nil, 200, &choices)
	if choices.Default != "t"+id3 {
		t.Fatal("legacy ascending=false must choose descending name", choices)
	}
	c.json("PATCH", "/data/re_report/"+id, map[string]any{"fileurl": "http://untrusted.invalid/a.jrxml"}, 422, nil)
	input := map[string]any{"ids": []string{"10010"}, "mode": "O", "template": "t" + id}
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	file := map[string]any{"filename": "test.jrxml", "content": printTestXML}
	c.json("PUT", "/bc/reports/"+id+"/file", file, 200, nil)
	c.json("PUT", "/bc/reports/"+id2+"/file", file, 200, nil)
	download := c.send("GET", "/bc/reports/"+id+"/file", nil)
	if download.Code != 200 || download.Body.String() != printTestXML || !strings.Contains(download.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(download.Body.String())
	}
	var result struct {
		HTML, Template string
		Rows           int
	}
	c.json("POST", "/bc/print/sys_table/preview", input, 200, &result)
	if !strings.Contains(result.HTML, "SYS_TABLE") || strings.Contains(result.HTML, "delete from") || result.Rows != 1 {
		t.Fatal(result)
	}
	c.json("PUT", "/bc/print/sys_table/preference", map[string]any{"template": "t" + id2, "format": "htm"}, 200, nil)
	var permission int
	var permissionExists bool
	if err = c.db.QueryRow(ctx, `select exists(select 1 from b_groupperm where group_id=1 and sys_directory_id=110203),
 coalesce((select permission from b_groupperm where group_id=1 and sys_directory_id=110203),3)`).Scan(&permissionExists, &permission); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if permissionExists {
			_, _ = c.db.Exec(ctx, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=110203", permission)
		} else {
			_, _ = c.db.Exec(ctx, "delete from b_groupperm where group_id=1 and sys_directory_id=110203")
		}
	})
	if _, err = c.db.Exec(ctx, `insert into b_groupperm(group_id,sys_directory_id,permission) values(1,110203,3)
 on conflict(group_id,sys_directory_id) do update set permission=3`); err != nil {
		t.Fatal(err)
	}
	input["mode"] = "L"
	c.json("POST", "/bc/print/sys_table/preview", input, 403, nil)
	if _, err = c.db.Exec(ctx, "update b_groupperm set permission=19 where group_id=1 and sys_directory_id=110203"); err != nil {
		t.Fatal(err)
	}
	input["mode"] = "L"
	input["template"] = ""
	input["ids"] = []string{"10010", "10011"}
	c.json("POST", "/bc/print/sys_table/preview", input, 200, &result)
	if result.Template != "t"+id2 || result.Rows != 2 {
		t.Fatal(result)
	}
	input["template"] = "t" + id
	c.json("POST", "/bc/print/sys_table/preview", input, 200, &result)
	if result.Template != "t"+id {
		t.Fatal("request must override preference")
	}
	input["template"] = "cx123"
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	input["template"] = "t" + id
	input["ids"] = []string{}
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	input["ids"] = []string{"10010", "10010"}
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	input["ids"] = make([]string, 101)
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	input["ids"] = []string{"10010"}
	c.json("POST", "/bc/print/sys_column/preview", input, 422, nil)
	// Same template disappears immediately when disabled or moved to another tenant.
	c.json("PATCH", "/data/re_report/"+id, map[string]any{"isactive": "N"}, 200, nil)
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	c.json("PATCH", "/data/re_report/"+id, map[string]any{"isactive": "Y"}, 200, nil)
	if _, err = c.db.Exec(ctx, "update re_report set sys_client_id=2 where id=$1", id); err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	c.json("GET", "/bc/reports/"+id+"/file", nil, 403, nil)
	if _, err = c.db.Exec(ctx, "update re_report set sys_client_id=1 where id=$1", id); err != nil {
		t.Fatal(err)
	}
	file["content"] = `<jasperReport><subreport/></jasperReport>`
	c.json("PUT", "/bc/reports/"+id+"/file", file, 422, nil)
	if got := c.send("GET", "/bc/reports/"+id+"/file", nil).Body.String(); got != printTestXML {
		t.Fatal("invalid upload replaced previous attachment")
	}
	c.json("PUT", "/bc/print/sys_table/preference", map[string]any{"template": "t" + id, "format": "pdf"}, 422, nil)
	if _, err = c.db.Exec(ctx, "update ad_user_pref set value='pdf' where sys_user_id=1 and module='sys_table.print' and name='format'"); err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	input["format"] = "htm"
	c.json("POST", "/bc/print/sys_table/preview", input, 200, nil)
	// Revoked row and field access applies to preview and attachment reads on every request.
	var oldFilter *string
	if err = c.db.QueryRow(ctx, "select filter from sys_table where id=10010").Scan(&oldFilter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_table set filter=$1 where id=10010", oldFilter) })
	if _, err = c.db.Exec(ctx, `update sys_table set filter='{"kind":"false"}' where id=10010`); err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	if _, err = c.db.Exec(ctx, "update sys_table set filter=$1 where id=10010", oldFilter); err != nil {
		t.Fatal(err)
	}
	var oldMask string
	if err = c.db.QueryRow(ctx, "select mask from sys_column where sys_table_id=10010 and dbname='NAME'").Scan(&oldMask); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_column set mask=$1 where sys_table_id=10010 and dbname='NAME'", oldMask)
	})
	if _, err = c.db.Exec(ctx, "update sys_column set mask=overlay(mask placing '0' from 8 for 1) where sys_table_id=10010 and dbname='NAME'"); err != nil {
		t.Fatal(err)
	}
	c.json("POST", "/bc/print/sys_table/preview", input, 422, nil)
	if _, err = c.db.Exec(ctx, "update sys_column set mask=$1 where sys_table_id=10010 and dbname='NAME'", oldMask); err != nil {
		t.Fatal(err)
	}
	var oldProps *string
	if err = c.db.QueryRow(ctx, "select props from sys_column where id=172105").Scan(&oldProps); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_column set props=$1 where id=172105", oldProps) })
	if _, err = c.db.Exec(ctx, `update sys_column set props='{"sgrade":999}' where id=172105`); err != nil {
		t.Fatal(err)
	}
	c.json("GET", "/bc/reports/"+id+"/file", nil, 403, nil)
	c.json("POST", "/bc/print/sys_table/preview", input, 403, nil)
	if _, err = c.db.Exec(ctx, "update sys_column set props=$1 where id=172105", oldProps); err != nil {
		t.Fatal(err)
	}
	c.json("DELETE", "/data/re_report/"+id, nil, 200, nil)
	var count int
	if err = c.db.QueryRow(ctx, "select count(*) from bc_report_file where report_id=$1", id).Scan(&count); err != nil || count != 0 {
		t.Fatal("attachment not removed", err)
	}
}
func TestSelectionOrder(t *testing.T) {
	choices := []printTemplateChoice{{Reference: "t1", Type: "L"}, {Reference: "t2", Type: "O"}, {Reference: "t3", Type: "O"}}
	if printDefault(choices, "", "O") != "t2" || printDefault(choices, "t3", "O") != "t3" ||
		printDefault(choices, "cx5", "O") != "cx5" || printDefault(choices, "t1", "O") != "t2" ||
		printDefault(choices, "t2", "L") != "t1" {
		t.Fatal("wrong precedence")
	}
}

func TestPreferenceIsolation(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var user int64
	err := c.db.QueryRow(ctx, `insert into xhsky_user(username,display_name,password_hash,sys_client_id,sys_org_id)
 select 'bc-'||gen_random_uuid(),'BC用户','unused',sys_client_id,sys_org_id from xhsky_user where id=1 returning id`).Scan(&user)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from xhsky_session where user_id=$1", user)
		_, _ = c.db.Exec(ctx, "delete from ad_user_pref where sys_user_id=$1", user)
		_, _ = c.db.Exec(ctx, "delete from xhsky_group_user where user_id=$1", user)
		_, _ = c.db.Exec(ctx, "delete from xhsky_user where id=$1", user)
	})
	if _, err = c.db.Exec(ctx, "insert into xhsky_group_user(user_id,group_id) values($1,1)", user); err != nil {
		t.Fatal(err)
	}
	token := random()
	if _, err = c.db.Exec(ctx, `insert into xhsky_session(token_hash,user_id,csrf,expires_at)
 values($1,$2,'bc-csrf',now()+interval '1 hour')`, hash(token), user); err != nil {
		t.Fatal(err)
	}
	other := &apiTest{t: t, app: c.app, db: c.db, cookie: &http.Cookie{Name: "xhsky_session", Value: token}, csrf: "bc-csrf"}
	id := c.create("re_report", map[string]any{"name": fmt.Sprintf("BC-pref-%d", time.Now().UnixNano()), "sys_table_id": "10010", "reporttype": "O"})
	var before, after struct{ Preferred string }
	c.json("GET", "/bc/print/sys_table/templates", nil, 200, &before)
	other.json("PUT", "/bc/print/sys_table/preference", map[string]any{"template": "t" + id, "format": "htm"}, 200, nil)
	c.json("GET", "/bc/print/sys_table/templates", nil, 200, &after)
	if before.Preferred != after.Preferred {
		t.Fatal("preference crossed users")
	}
	other.json("GET", "/bc/print/sys_table/templates", nil, 200, &after)
	if after.Preferred != "t"+id {
		t.Fatal(after)
	}
	other.json("DELETE", "/bc/print/sys_table/preference", nil, 200, nil)
	other.json("GET", "/bc/print/sys_table/templates", nil, 200, &after)
	if after.Preferred != "" {
		t.Fatal(after)
	}
}
