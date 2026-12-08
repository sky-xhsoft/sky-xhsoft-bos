package workflow_test

import (
	"context"
	"fmt"
	"testing"
	"xh-sky/server/internal/testfixtures"

	"xh-sky/server/internal/security"
	"xh-sky/server/internal/workflow"
)

func TestWorkflowPolicyIntegration(t *testing.T) {
	f := runtimeSetup(t)
	ctx := context.Background()
	u := f.user("M1范围主体")
	reviewer := f.user("M1任务主体")
	pid, phase := f.flow("m1-scope", 1, []int64{reviewer}, nil)
	id := f.doc("m1-scope")
	other := f.doc("m1-other")
	r := f.start(id)

	// Isolate policy mutations, while exercising the same nested transaction path
	// used by HTTP. No policy state leaks into the other stream's tests.
	tx, err := security.BeginPolicy(ctx, f.db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	runtime := *f.svc
	runtime.DB = tx
	var group int64
	if err = tx.QueryRow(ctx, "insert into xhsky_group(name) values($1) returning id", f.key()).Scan(&group); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "insert into xhsky_group_user(group_id,user_id) values($1,$2),($1,$3)", group, u, reviewer); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter)
 values($1,130202,3,'{"kind":"false"}')`, group); err != nil {
		t.Fatal(err)
	}
	if err = workflow.AuthorizeParents(ctx, tx, u, "au_phase", phase, map[string]any{"name": "new"}); err == nil {
		t.Fatal("parent table grant bypassed its record scope")
	}
	if _, err = tx.Exec(ctx, `update b_groupperm set sqlfilter=$2 where group_id=$1 and sys_directory_id=130202`,
		group, fmt.Sprintf(`{"kind":"predicate","field":"id","op":"eq","values":[%d]}`, pid)); err != nil {
		t.Fatal(err)
	}
	if err = workflow.AuthorizeParents(ctx, tx, u, "au_phase", phase, map[string]any{"name": "new"}); err != nil {
		t.Fatal("in-scope parent edit", err)
	}
	setGrant := func(bits int, target int64) {
		t.Helper()
		_, e := tx.Exec(ctx, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values($1,973020,$2,$3)
 on conflict(group_id,sys_directory_id) do update set permission=excluded.permission,sqlfilter=excluded.sqlfilter`,
			group, bits, fmt.Sprintf(`{"kind":"predicate","field":"id","op":"eq","values":[%d]}`, target))
		if e != nil {
			t.Fatal(e)
		}
	}
	setGrant(5, id)
	if _, err = runtime.Detail(ctx, u, testfixtures.Document, id, 0); err != nil {
		t.Fatal("in-scope read", err)
	}
	if _, err = runtime.Detail(ctx, u, testfixtures.Document, other, 0); err == nil {
		t.Fatal("out-of-scope read allowed")
	}
	if _, err = runtime.Execute(ctx, u, workflow.Command{Table: testfixtures.Document, Action: "submit", ID: other, Version: 1}, f.key()); err == nil {
		t.Fatal("out-of-scope submit allowed")
	}
	if _, err = tx.Exec(ctx, `update sys_column set props='{"sgrade":999}' where sys_table_id=973000 and dbname='AMOUNT_CENTS'`); err != nil {
		t.Fatal(err)
	}
	detail, err := runtime.Detail(ctx, reviewer, testfixtures.Document, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, exposed := detail["document"].(map[string]any)["amount_cents"]; exposed {
		t.Fatal("workflow detail bypassed field grade")
	}
	if _, err = runtime.Execute(ctx, reviewer,
		workflow.Command{Table: testfixtures.Document, Action: "comment", ID: id, Comments: "M1受限批注"}, f.key()); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `update sys_column set props='{"sgrade":999}' where sys_table_id=130010 and dbname='CONTENT'`); err != nil {
		t.Fatal(err)
	}
	detail, err = runtime.Detail(ctx, reviewer, testfixtures.Document, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, comment := range detail["comments"].([]map[string]any) {
		if _, exposed := comment["content"]; exposed {
			t.Fatal("workflow history bypassed field grade")
		}
	}
	setGrant(0, id)
	if _, err = runtime.Detail(ctx, reviewer, testfixtures.Document, id, 0); err == nil {
		t.Fatal("task relationship bypassed explicit revocation")
	}
	if _, err = runtime.Execute(ctx, reviewer,
		workflow.Command{Table: testfixtures.Document, Action: "accept", PhaseID: r.PhaseID, Version: 1}, f.key()); err == nil {
		t.Fatal("revoked reviewer still voted")
	}
	setGrant(3, other)
	if _, err = runtime.Execute(ctx, u, workflow.Command{Table: testfixtures.Document, Action: "submit", ID: other, Version: 1}, f.key()); err == nil {
		t.Fatal("write implied submit")
	}
	setGrant(5, other)
	command := workflow.Command{Table: testfixtures.Document, Action: "submit", ID: other, Version: 1}
	key := f.key()
	if _, err = runtime.Execute(ctx, u, command, key); err != nil {
		t.Fatal("explicit submit grant", err)
	}
	setGrant(1, other)
	if _, err = runtime.Execute(ctx, u, command, key); err == nil {
		t.Fatal("idempotent replay bypassed revocation")
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if row := f.row(testfixtures.Document, other); row["status"] != float64(1) || row["version"] != float64(1) {
		t.Fatal("runtime committed outside its caller's policy transaction", row)
	}
}
