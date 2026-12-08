package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestSheetNumberConfigAndRollback(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var obtain, sequence *string
	const where = " where sys_table_id=10005 and dbname='COMMENTS'"
	if err := c.db.QueryRow(ctx, "select obtainmanner,sequencename from sys_column"+where).Scan(&obtain, &sequence); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("CX2_SEQ_%d", time.Now().UnixNano())
	var sequenceID int64
	if err := c.db.QueryRow(ctx, `insert into sys_sequence(name,vformat,incrementno,startno,currentnext,cycletype,isactive)
 values($1,'CX2-{next:4}',1,1,0,'N','Y') returning id`, name).Scan(&sequenceID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_column set obtainmanner=$1,sequencename=$2"+where, obtain, sequence)
		_, _ = c.db.Exec(ctx, "delete from b_sequence_request where sequence_id=$1", sequenceID)
		_, _ = c.db.Exec(ctx, "delete from sys_sequence where id=$1", sequenceID)
	})
	configure := func(value string) {
		t.Helper()
		if _, err := c.db.Exec(ctx, "update sys_column set obtainmanner='sheetNo',sequencename=$1"+where, value); err != nil {
			t.Fatal(err)
		}
	}
	configure(name)
	counter := func(want int64) {
		t.Helper()
		var next, requests int64
		if err := c.db.QueryRow(ctx, "select currentnext,(select count(*) from b_sequence_request where sequence_id=$1) from sys_sequence where id=$1", sequenceID).
			Scan(&next, &requests); err != nil {
			t.Fatal(err)
		}
		if next != want || requests != want {
			t.Fatalf("next=%d requests=%d want=%d", next, requests, want)
		}
	}
	c.app.MutationHook = func(_ context.Context, _ pgx.Tx, event MutationEvent) error {
		if event.Table == "sys_limitvalue_group" && event.Stage == "AC" {
			return fail(422, "CX2 late failure")
		}
		return nil
	}
	c.json("POST", "/data/sys_limitvalue_group", map[string]any{"name": "CX2失败不消耗"}, 422, nil)
	counter(0)
	c.app.MutationHook = nil
	id := c.create("sys_limitvalue_group", map[string]any{"name": "CX2序号成功"})
	counter(1)
	var row map[string]any
	c.json("GET", "/data/sys_limitvalue_group/"+id, nil, 200, &row)
	if row["comments"] != "CX2-0001" {
		t.Fatal(row["comments"])
	}
	c.json("PATCH", "/data/sys_limitvalue_group/"+id, map[string]any{"name": "CX2修改不取号"}, 200, nil)
	counter(1)
	for _, value := range []string{"CX2_NONEXISTENT", ""} {
		configure(value)
		w := c.send("POST", "/data/sys_limitvalue_group", map[string]any{"name": "CX2错误配置"})
		if w.Code != 422 || !strings.Contains(w.Body.String(), "单据编号生成器") || !strings.Contains(w.Body.String(), value) {
			t.Fatalf("bad generator: %d %s", w.Code, w.Body)
		}
		counter(1)
	}
	configure(name)
	for _, change := range []string{"isactive='N'", "isactive='Y',sys_client_id=987654"} {
		if _, err := c.db.Exec(ctx, "update sys_sequence set "+change+" where id=$1", sequenceID); err != nil {
			t.Fatal(err)
		}
		w := c.send("POST", "/data/sys_limitvalue_group", map[string]any{"name": "CX2不可用生成器"})
		if w.Code != 422 || !strings.Contains(w.Body.String(), name) {
			t.Fatalf("unavailable: %d %s", w.Code, w.Body)
		}
		counter(1)
	}
}

func TestSheetNumberUsesSavingTransaction(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	name := fmt.Sprintf("CX2_TX_%d", time.Now().UnixNano())
	if _, err = tx.Exec(ctx, `insert into sys_sequence(name,vformat,incrementno,startno,currentnext,cycletype,isactive)
 values($1,'TX-{next:3}',1,1,0,'N','Y')`, name); err != nil {
		t.Fatal(err)
	}
	publishTestMetadata(t, tx)
	// No transaction in request context: allocation sees the publication in the
	// explicit transaction, and both publication and allocation roll back together.
	req := httptest.NewRequest("POST", "/", nil).WithContext(context.WithValue(ctx, userKey, identity{ID: 1}))
	got, err := c.app.sheetNumber(req, tx, Field{Label: "单号", Sequence: name})
	if err != nil || got != "TX-001" {
		t.Fatalf("transaction number: %v %v", got, err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var exists bool
	if err = c.db.QueryRow(ctx, "select exists(select 1 from sys_sequence where name=$1)", name).Scan(&exists); err != nil || exists {
		t.Fatal("sequence escaped rollback", err)
	}
}
