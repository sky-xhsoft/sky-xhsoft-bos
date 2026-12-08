package app

import (
	"context"
	"testing"
	"time"
)

func TestObtainAuditOnModify(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	for _, key := range []string{"ORDERNO", "COMMENTS"} {
		var obtain, mask, mod, coltype *string
		if err := c.db.QueryRow(ctx, `select obtainmanner,mask,modifiable,coltype from sys_column
 where sys_table_id=10011 and dbname=$1`, key).Scan(&obtain, &mask, &mod, &coltype); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := c.db.Exec(ctx, `update sys_column set obtainmanner=$1,mask=$2,modifiable=$3,coltype=$4
 where sys_table_id=10011 and dbname=$5`, obtain, mask, mod, coltype, key); err != nil {
				t.Error(err)
			}
		})
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`update sys_column set obtainmanner=case dbname when 'ORDERNO' then 'operate' else 'sysdate' end,
 mask='1111111111',modifiable='Y', coltype=case dbname when 'COMMENTS' then 'DATE' else coltype end
 where sys_table_id=10011 and dbname in('ORDERNO','COMMENTS')`)
	id := c.create("sys_tablecategory", map[string]any{"name": "CX2自定义审计", "sys_subsystem_id": 1})
	check := func(wantOperator int64, changed bool) {
		t.Helper()
		var operator int64
		var stamp string
		if err := c.db.QueryRow(ctx, "select orderno,comments from sys_tablecategory where id=$1", id).Scan(&operator, &stamp); err != nil {
			t.Fatal(err)
		}
		if operator != wantOperator {
			t.Fatalf("operator=%d", operator)
		}
		date, err := time.Parse(time.RFC3339, stamp)
		if err != nil || (date.Year() > 2020) != changed {
			t.Fatalf("date=%s err=%v", stamp, err)
		}
	}
	check(1, true)
	reset := func() {
		exec("update sys_tablecategory set orderno=99,comments='2000-01-01T00:00:00Z' where id=$1", id)
	}
	reset()
	exec(`update sys_tablecategory set ownerid=null,creationdate='2000-01-01',modifierid=null,modifieddate='2000-01-01' where id=$1`, id)
	c.json("PATCH", "/data/sys_tablecategory/"+id, map[string]any{"name": "CX2修改审计"}, 200, nil)
	check(1, true)
	var owner *int64
	var modifier int64
	var created, modified time.Time
	if err := c.db.QueryRow(ctx, "select ownerid,modifierid,creationdate,modifieddate from sys_tablecategory where id=$1", id).
		Scan(&owner, &modifier, &created, &modified); err != nil {
		t.Fatal(err)
	}
	if owner != nil || modifier != 1 || created.Year() != 2000 || modified.Year() < 2020 {
		t.Fatalf("standard audit: %v %d %v %v", owner, modifier, created, modified)
	}
	var m Model
	c.json("GET", "/meta/sys_tablecategory", nil, 200, &m)
	for _, key := range []string{"orderno", "comments"} {
		if f := m.field(key); f == nil || bit(f.Mask, 1) || bit(f.Mask, 3) {
			t.Fatalf("client write enabled: %+v", f)
		}
		c.json("PATCH", "/data/sys_tablecategory/"+id, map[string]any{key: "123"}, 422, nil)
	}
	for _, config := range []string{"mask='1010111111'", "mask='1111111111',modifiable='N'"} {
		exec("update sys_column set " + config + " where sys_table_id=10011 and dbname in('ORDERNO','COMMENTS')")
		reset()
		c.json("PATCH", "/data/sys_tablecategory/"+id, map[string]any{"name": "CX2保持只读审计"}, 200, nil)
		check(99, false)
	}
}
