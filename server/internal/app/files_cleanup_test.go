package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
)

func cleanupTestFile(t *testing.T, tx pgx.Tx, age string) string {
	t.Helper()
	id := randomFileID()
	_, err := tx.Exec(context.Background(), `insert into xhsky_upload_file(id,sha256,content_type,size,data,sys_client_id,ownerid,creationdate,last_uploaded_at)
 values($1,$2,'image/png',1,$3,1,1,now()-$4::interval,now()-$4::interval)`, id, id+id, []byte{1}, age)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestImageCleanupReferencesAndGrace(t *testing.T) {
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
	old := cleanupTestFile(t, tx, "25 hours")
	fresh := cleanupTestFile(t, tx, "23 hours")
	referenced := cleanupTestFile(t, tx, "48 hours")
	reused := cleanupTestFile(t, tx, "48 hours")
	logical := cleanupTestFile(t, tx, "48 hours")
	exec("update xhsky_upload_file set last_uploaded_at=now() where id=$1", reused)
	// Even disabled metadata and disabled rows protect a file, without tenant/UI filters.
	exec(`update sys_column set displaytype='image',isactive='N',props='{"sgrade":99999}' where sys_table_id=10005 and dbname='COMMENTS'`)
	exec(`insert into sys_limitvalue_group(name,comments,isactive) values('CX2隐藏引用',$1,'N')`, uploadPath+"/"+referenced)
	// Only the logical projection is marked image; its out-of-filter real rows still count.
	exec("update sys_column set displaytype='obj_image' where sys_table_id=971200 and dbname='NAME'")
	exec("insert into q4_test_tree_node(name,region) values($1,'WEST')", uploadPath+"/"+logical)
	publishTestMetadata(t, tx)
	deleted, columns, err := cleanupImages(ctx, tx)
	if err != nil || deleted != 1 || columns < 2 {
		t.Fatalf("cleanup: %d %d %v", deleted, columns, err)
	}
	for _, id := range []string{old, fresh, referenced, reused, logical} {
		var exists bool
		if err := tx.QueryRow(ctx, "select exists(select 1 from xhsky_upload_file where id=$1)", id).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists != (id != old) {
			t.Fatalf("file %s exists=%v", id, exists)
		}
	}
	if n, _, err := cleanupImages(ctx, tx); err != nil || n != 0 {
		t.Fatalf("idempotent: %d %v", n, err)
	}
}

func TestImageCleanupRollbackAndSaveRace(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := security.BeginPolicy(ctx, c.db, false)
	if err != nil {
		t.Fatal(err)
	}
	id := cleanupTestFile(t, tx, "48 hours")
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from xhsky_upload_file where id=$1", id) })
	// A failing job rolls its deletion back.
	tx, err = security.BeginPolicy(ctx, c.db, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = cleanupImages(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var exists bool
	if err = c.db.QueryRow(ctx, "select exists(select 1 from xhsky_upload_file where id=$1)", id).Scan(&exists); err != nil || !exists {
		t.Fatal("rollback lost file", err)
	}
	// Hold the same shared lock as a save, write a reference, then start cleanup.
	writer, err := security.BeginPolicy(ctx, c.db, false)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback(ctx)
	var recordID int64
	if err = writer.QueryRow(ctx, "insert into q4_test_fields(name,photo,isactive) values('CX2并发保存',$1,'Y') returning id", uploadPath+"/"+id).
		Scan(&recordID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from q4_test_fields where id=$1", recordID) })
	started, done := make(chan struct{}), make(chan error, 1)
	go func() {
		tx, e := c.db.Begin(ctx)
		if e != nil {
			done <- e
			return
		}
		defer tx.Rollback(ctx)
		close(started)
		_, _, e = cleanupImages(ctx, tx)
		if e == nil {
			e = tx.Commit(ctx)
		}
		done <- e
	}()
	<-started
	select {
	case err := <-done:
		t.Fatalf("cleanup crossed active save: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if err = writer.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cleanup did not resume")
	}
	if err = c.db.QueryRow(ctx, "select exists(select 1 from xhsky_upload_file where id=$1)", id).Scan(&exists); err != nil || !exists {
		t.Fatal("committed reference lost file", err)
	}
	// A form held past the grace period cannot persist a deleted or foreign file URL.
	for _, url := range []string{uploadPath + "/" + randomFileID()} {
		w := c.send("PATCH", fmt.Sprintf("/data/q4_test_fields/%d", recordID), map[string]any{"photo": url})
		if w.Code != 422 || !strings.Contains(w.Body.String(), "请重新上传") {
			t.Fatalf("expired save: %d %s", w.Code, w.Body)
		}
	}
}

func TestImageCleanupSchedulerWorker(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	if err := c.app.EnsureImageCleanupSchedule(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.app.EnsureImageCleanupSchedule(ctx); err != nil {
		t.Fatal(err)
	}
	var instances int
	if err := c.db.QueryRow(ctx, "select count(*) from sys_pinstance where id=$1", imageCleanupQueue).Scan(&instances); err != nil || instances != 1 {
		t.Fatal(instances, err)
	}
	// Restrict this worker to the fixture queue without touching other queued work.
	tag := "cx2-image-cleanup-test"
	var svrs *string
	var enabled bool
	var next *time.Time
	if err := c.db.QueryRow(ctx, "select svrs,enabled,next_fire_at from sys_processqueue where id=$1", imageCleanupQueue).Scan(&svrs, &enabled,
		&next); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_processqueue set svrs=$2,enabled=$3,next_fire_at=$4 where id=$1", imageCleanupQueue, svrs, enabled, next)
		for _, q := range []string{
			"delete from xhsky_c_job_log where run_id in(select id from xhsky_c_job_run where queue_id=$1)",
			"delete from xhsky_c_job_attempt where run_id in(select id from xhsky_c_job_run where queue_id=$1)",
			"delete from xhsky_c_job_run where queue_id=$1", "delete from xhsky_c_job_cycle where queue_id=$1",
		} {
			_, _ = c.db.Exec(ctx, q, imageCleanupQueue)
		}
	})
	if _, err := c.db.Exec(ctx, "update sys_processqueue set svrs=$2,enabled=true,next_fire_at=now()-interval '1 second' where id=$1",
		imageCleanupQueue, tag); err != nil {
		t.Fatal(err)
	}
	c.app.System.WorkerTag = tag
	if err := c.app.System.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	var runID int64
	if err := c.db.QueryRow(ctx, "select id from xhsky_c_job_run where queue_id=$1 and status='queued' order by id desc limit 1", imageCleanupQueue).
		Scan(&runID); err != nil {
		t.Fatal("schedule did not enqueue", err)
	}
	// Claim may also see shared empty-tag queues; existing due runs are not changed.
	for i := 0; i < 20; i++ {
		if _, err := c.app.System.RunOnce(ctx, "cx2-image-test"); err != nil {
			t.Fatal(err)
		}
		var status, message string
		if err := c.db.QueryRow(ctx, "select status,message from xhsky_c_job_run where id=$1", runID).Scan(&status, &message); err != nil {
			t.Fatal(err)
		}
		if status == "succeeded" {
			if !strings.Contains(message, "已清理") {
				t.Fatal(message)
			}
			return
		}
		if status != "queued" {
			t.Fatalf("worker: %s %s", status, message)
		}
	}
	t.Fatal("worker did not execute cleanup")
}

func TestImageCleanupScanFailure(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id := cleanupTestFile(t, tx, "48 hours")
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from xhsky_upload_file where id=$1", id) })
	tx, err = c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Simulate a schema/publication mismatch; a failed scan must never imply no references.
	if _, err = tx.Exec(ctx, "alter table q4_test_fields rename column photo to cx2_missing_photo"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = cleanupImages(ctx, tx); err == nil {
		t.Fatal("missing physical image column ignored")
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var exists bool
	if err = c.db.QueryRow(ctx, "select exists(select 1 from xhsky_upload_file where id=$1)", id).Scan(&exists); err != nil || !exists {
		t.Fatal("scan failure deleted file", err)
	}
}

func TestImageCleanupCImageValidation(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `update sys_column set displaytype='image' where dbname='DESCRIPTION'
 and sys_table_id=(select id from sys_table where name='SYS_PROCESS')`); err != nil {
		t.Fatal(err)
	}
	sub, err := taskSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	publishTestMetadata(t, tx)
	err = c.app.systemResolveReferences(ctx, tx, sub, "sys_process", 0, map[string]any{"description": uploadPath + "/" + randomFileID()})
	if err == nil || !strings.Contains(err.Error(), "请重新上传") {
		t.Fatalf("C-owned image save: %v", err)
	}
}

func TestImageCleanupRequiresAdministrator(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	id := cleanupTestFile(t, tx, "48 hours")
	if _, err = tx.Exec(ctx, "delete from b_security_admin where user_id=1"); err != nil {
		t.Fatal(err)
	}
	publishTestMetadata(t, tx)
	_, err = c.app.cleanupImageJob(ctx, tx, system.RunContext{Subject: system.Subject{UserID: 1, TenantID: 1, OrgID: 1}})
	if err == nil || !strings.Contains(err.Error(), "管理员权限") {
		t.Fatalf("unauthorized cleanup: %v", err)
	}
	var exists bool
	if err = tx.QueryRow(ctx, "select exists(select 1 from xhsky_upload_file where id=$1)", id).Scan(&exists); err != nil || !exists {
		t.Fatal("unauthorized cleanup deleted file", err)
	}
}
