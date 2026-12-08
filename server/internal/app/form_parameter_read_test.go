package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

type parameterValue struct {
	Code, Type, Value string
}

// The business read endpoint needs query permission on the form, an explicit
// business_readable flag, and resolves tenant parameters for the caller only.
func TestBusinessParameterRead(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	var form int64
	if err := c.db.QueryRow(context.Background(), "select id from sys_table where lower(name)='sys_announcement'").Scan(&form); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, id := range []string{"9450831", "9450832", "9450833"} {
			execSQL(t, c, "delete from xhsky_session where user_id=$1::bigint", id)
			execSQL(t, c, "delete from xhsky_group_user where user_id=$1::bigint", id)
			execSQL(t, c, "delete from xhsky_user where id=$1::bigint", id)
		}
		execSQL(t, c, "delete from b_groupperm where group_id in (9450831,9450832)")
		execSQL(t, c, "delete from xhsky_group where id in (9450831,9450832)")
		execSQL(t, c, "delete from sys_form_parameter where code like 'ftgt_%'")
		execSQL(t, c, "delete from sys_param where name='ftgt.target'")
		c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	})
	execSQL(t, c, `insert into xhsky_user(id,username,password_hash,display_name,sys_client_id) values
 (9450831,'ftgt-a','unused','租户一读者',1),(9450832,'ftgt-b','unused','租户二读者',2),(9450833,'ftgt-c','unused','无权限',1);
 insert into xhsky_group(id,name,sys_client_id) values(9450831,'FTGT 租户一',1),(9450832,'FTGT 租户二',2);
 insert into xhsky_group_user(user_id,group_id) values(9450831,9450831),(9450832,9450832);
 insert into b_groupperm(group_id,sys_directory_id,permission) values(9450831,187815,1),(9450832,187815,1);
 insert into sys_param(sys_client_id,name,valuetype,value,isactive,is_show) values
 (1,'ftgt.target','N','100','Y','Y'),(2,'ftgt.target','N','200','Y','Y')`)
	client := func(id int64, csrf string) *apiTest {
		token := random()
		execSQL(t, c, "insert into xhsky_session(token_hash,user_id,csrf,expires_at) values($1,$2,$3,now()+interval '1 hour')", hash(token), id, csrf)
		u := *c
		u.cookie, u.csrf = &http.Cookie{Name: "xhsky_session", Value: token}, csrf
		return &u
	}
	a, b, none := client(9450831, "ftgt-a"), client(9450832, "ftgt-b"), client(9450833, "ftgt-c")
	for code, definition := range map[string]string{
		"ftgt_open":   `{"type":"N","value":"1000","business_readable":true}`,
		"ftgt_closed": `{"type":"N","value":"5"}`,
		"ftgt_tenant": `{"type":"N","tenant_parameter":"ftgt.target","business_readable":true}`,
	} {
		draft := map[string]any{"code": code, "definition": json.RawMessage(definition)}
		c.json("PUT", fmt.Sprintf("/forms/%d/parameters", form), draft, 200, nil)
	}
	const base = "/form-parameters/sys_announcement/"
	// Drafts are invisible until published.
	a.json("GET", base+"ftgt_open", nil, 404, nil)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)

	var got parameterValue
	a.json("GET", base+"ftgt_open", nil, 200, &got)
	if got.Value != "1000" || got.Type != "N" || got.Code != "ftgt_open" {
		t.Fatal(got)
	}
	a.json("GET", base+"ftgt_closed", nil, 404, nil) // not marked business-readable
	a.json("GET", base+"ftgt_missing", nil, 404, nil)
	none.json("GET", base+"ftgt_open", nil, 403, nil) // no query permission
	c.json("GET", base+"ftgt_closed", nil, 404, nil)  // even for the administrator
	a.json("GET", base+"ftgt_tenant", nil, 200, &got)
	if got.Value != "100" {
		t.Fatal(got)
	}
	b.json("GET", base+"ftgt_tenant", nil, 200, &got)
	if got.Value != "200" {
		t.Fatal(got)
	}
	// Removing the permission removes the read.
	execSQL(t, c, "delete from b_groupperm where group_id=9450831")
	a.json("GET", base+"ftgt_open", nil, 403, nil)
}
