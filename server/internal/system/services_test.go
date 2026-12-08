package system

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func ownAccount(t *testing.T, db *pgxpool.Pool) Subject {
	t.Helper()
	hash, _ := bcrypt.GenerateFromPassword([]byte("LocalTesting-123456"), bcrypt.MinCost)
	var id int64
	err := db.QueryRow(context.Background(), "insert into xhsky_user(username,display_name,password_hash) values($1,'本地测试用户',$2) returning id",
		fmt.Sprint("Cuser", time.Now().UnixNano()), string(hash)).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(context.Background(), "insert into xhsky_group_user(user_id,group_id) values($1,2)", id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, q := range []string{"delete from ad_user_pref where sys_user_id=$1", "delete from xhsky_c_option_version where user_id=$1",
			"delete from xhsky_group_user where user_id=$1", "delete from xhsky_session where user_id=$1", "delete from xhsky_user where id=$1"} {
			if _, e := db.Exec(context.Background(), q, id); e != nil {
				t.Error(e)
			}
		}
	})
	return Subject{UserID: id, TenantID: 1, OrgID: 1}
}
func TestSaveOwnOptionsAtomicVersionAndOtherModules(t *testing.T) {
	db := migratedDB(t)
	s := NewService(db)
	sub := ownAccount(t, db)
	ctx := context.Background()
	_, err := db.Exec(ctx, "insert into ad_user_pref(sys_user_id,module,name,value) values($1,'grid','width','160')", sub.UserID)
	if err != nil {
		t.Fatal(err)
	}
	original, err := s.GetOptions(ctx, sub)
	if err != nil {
		t.Fatal(err)
	}
	if len(original.Definitions) != 9 || original.Values["REFTIME"] != "300" || original.Values["FAV_SHOW"] != "Y" {
		t.Fatal("definition defaults missing", original)
	}
	saved, err := s.SaveOptions(ctx, sub, map[string]string{"REFTIME": "1", "FAV_SHOW": "N"}, original.Version)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Sources["REFTIME"] != "user" || saved.Values["REFTIME"] != "1" || saved.Version != 2 {
		t.Fatal("override not applied")
	}
	if _, err = s.SaveOptions(ctx, sub, map[string]string{"REFTIME": "0", "FAV_SHOW": "Y"}, saved.Version); err == nil {
		t.Fatal("invalid option accepted")
	}
	after, err := s.GetOptions(ctx, sub)
	if err != nil || after.Values["FAV_SHOW"] != "N" || after.Version != 2 {
		t.Fatal("partial save escaped rollback")
	}
	if _, err = s.SaveOptions(ctx, sub, map[string]string{"FAKE_NINTH_KEY": "Y"}, after.Version); err == nil {
		t.Fatal("unknown key accepted")
	}
	var successes atomic.Int64
	var wg sync.WaitGroup
	for _, v := range []string{"2", "3"} {
		wg.Add(1)
		go func(value string) {
			defer wg.Done()
			if _, e := s.SaveOptions(ctx, sub, map[string]string{"REFTIME": value}, after.Version); e == nil {
				successes.Add(1)
			}
		}(v)
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatal("concurrent option save lost CAS")
	}
	var value string
	err = db.QueryRow(ctx, "select value from ad_user_pref where sys_user_id=$1 and module='grid'", sub.UserID).Scan(&value)
	if err != nil || value != "160" {
		t.Fatal("other module preferences deleted", err)
	}
}
func TestPasswordRequiresCurrentPasswordAndRevokesAllSessions(t *testing.T) {
	db := migratedDB(t)
	s := NewService(db)
	sub := ownAccount(t, db)
	ctx := context.Background()
	_, err := db.Exec(ctx, `insert into xhsky_session(token_hash,user_id,csrf,expires_at) values($1,$3,'csrf',now()+interval '1 hour'),
 ($2,$3,'csrf2',now()+interval '1 hour')`, fmt.Sprint("Csession1", sub.UserID), fmt.Sprint("Csession2", sub.UserID), sub.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ChangePassword(ctx, sub, "wrong", "NewLocalTesting-123", "NewLocalTesting-123"); err == nil {
		t.Fatal("old password bypassed")
	}
	if err = s.ChangePassword(ctx, sub, "LocalTesting-123456", "NewLocalTesting-123", "mismatch"); err == nil {
		t.Fatal("mismatch accepted")
	}
	if err = s.ChangePassword(ctx, sub, "LocalTesting-123456", "NewLocalTesting-123", "NewLocalTesting-123"); err != nil {
		t.Fatal(err)
	}
	var count int
	var hash string
	_ = db.QueryRow(ctx, "select count(*) from xhsky_session where user_id=$1", sub.UserID).Scan(&count)
	_ = db.QueryRow(ctx, "select password_hash from xhsky_user where id=$1", sub.UserID).Scan(&hash)
	if count != 0 || hash == "NewLocalTesting-123" || bcrypt.CompareHashAndPassword([]byte(hash), []byte("NewLocalTesting-123")) != nil {
		t.Fatal("password storage/session policy")
	}
}
func TestParametersTypedScopeAndApplyModes(t *testing.T) {
	db := migratedDB(t)
	s := NewService(db)
	sub := Subject{UserID: 1, TenantID: 1, OrgID: 1}
	ctx := context.Background()
	name := fmt.Sprint("Cparam", time.Now().UnixNano())
	row, err := s.Save(ctx, sub, "sys_param", 0, map[string]any{"name": name, "description": "测试参数", "valuetype": "N", "parmtype": "本地",
		"valuelist": "不限制", "description_dis": "不限制", "defaultvalue": "2", "value": "2", "is_show": "Y"})
	if err != nil {
		t.Fatal(err)
	}
	id := integer(row["id"])
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), "delete from sys_param where id=$1", id) })
	// Oracle empty-string NULL semantics do not turn nonempty whitespace into fallback.
	_, _ = db.Exec(ctx, "update sys_param set value='   ' where id=$1", id)
	if actual, e := s.ResolveParameter(ctx, Subject{UserID: 1, TenantID: 1, OrgID: 1}, name, "fallback"); e != nil || actual != "   " {
		t.Fatal("nonempty whitespace lost", actual, e)
	}
	_, _ = db.Exec(ctx, "update sys_param set value=NULL where id=$1", id)
	if actual, e := s.ResolveParameter(ctx, Subject{UserID: 1, TenantID: 1, OrgID: 1}, name, "fallback"); e != nil || actual != "fallback" {
		t.Fatal("NULL fallback lost", actual, e)
	}
	_, _ = db.Exec(ctx, "update sys_param set value='2' where id=$1", id)
	var version int64
	_ = db.QueryRow(ctx, "select version from sys_param where id=$1", id).Scan(&version)
	if _, err = s.Save(ctx, sub, "sys_v_param", id, map[string]any{"version": version, "value": "bad"}); err == nil {
		t.Fatal("N accepted text")
	}
	if _, err = s.Save(ctx, sub, "sys_v_param", id, map[string]any{"version": version, "name": "renamed"}); err == nil {
		t.Fatal("alias immutable name edited")
	}
	if _, err = s.Save(ctx, Subject{UserID: 1, TenantID: 2, OrgID: 1}, "sys_v_param", id, map[string]any{"version": version, "value": "3"}); err == nil {
		t.Fatal("foreign tenant changed parameter")
	}
	updated, err := s.Save(ctx, sub, "sys_v_param", id, map[string]any{"version": version, "isactive": "N"})
	if err != nil || updated["exited_view"] != true {
		t.Fatal("deactivate failed", updated, err)
	}
	if _, err = s.EffectiveParameter(ctx, sub, id); err == nil {
		t.Fatal("inactive value leaked into alias")
	}
	if err = validateTyped("B", "long text", false, 255, false); err != nil {
		t.Fatal("process B must mean long text")
	}
	if err = validateTyped("B", "long text", false, 255, true); err == nil {
		t.Fatal("parameter B must mean boolean")
	}
	if value, e := s.ResolveParameter(ctx, Subject{UserID: 1, TenantID: 1, OrgID: 1}, "does-not-exist", "fallback"); e == nil || value != "" {
		t.Fatal("missing parameter silently fell back")
	}
}
func TestRetiredBeginningCannotBeSavedOrImported(t *testing.T) {
	svc := NewService(nil)
	for _, table := range []string{"c_begiinning", "c_begiinningitem", "c_begiinning_storyitem"} {
		if Owned(table) || SourceMask(table) != "" {
			t.Fatal("retired C ownership", table)
		}
		if _, err := svc.Save(context.Background(), Subject{}, table, 0, map[string]any{}); err == nil {
			t.Fatal("retired write accepted", table)
		}
		report, err := PlanImport(context.Background(), nil, []ImportRow{{Table: table, ID: "1", Values: map[string]string{}}}, "UTC")
		if err != nil || report.Ready || len(report.Issues) != 1 || report.Issues[0].Code != "unpublished_table" {
			t.Fatal("retired import accepted", table, report, err)
		}
	}
}

type fakeSender struct {
	fail    string
	unknown bool
	calls   atomic.Int64
}

func (f *fakeSender) Send(_ context.Context, d Delivery) (SendReceipt, error) {
	f.calls.Add(1)
	if f.unknown {
		return SendReceipt{}, UnknownError{"provider uncertain"}
	}
	if d.Address == f.fail {
		return SendReceipt{}, errors.New("known failure")
	}
	return SendReceipt{Provider: "local-test", Status: "recorded", RequestID: d.DedupeKey}, nil
}
func cleanupMessages(t *testing.T, db *pgxpool.Pool, notice int64) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		tx, e := db.Begin(ctx)
		if e != nil {
			t.Error(e)
			return
		}
		defer tx.Rollback(ctx)
		ids := []string{}
		instances := []int64{}
		rows, e := tx.Query(ctx, "select id::text from sys_message where notice_id=$1 or source_message_id in(select id from sys_message where notice_id=$1)", notice)
		if e != nil {
			t.Error(e)
			return
		}
		for rows.Next() {
			var id string
			_ = rows.Scan(&id)
			ids = append(ids, id)
		}
		rows.Close()
		rows, e = tx.Query(ctx, "select instance_id from xhsky_c_job_run where params->>'message_id'=any($1::text[])", ids)
		if e != nil {
			t.Error(e)
			return
		}
		for rows.Next() {
			var id int64
			_ = rows.Scan(&id)
			instances = append(instances, id)
		}
		rows.Close()
		for _, q := range []string{
			"delete from sys_pinstance_log where sys_pinstance_id=any($1::bigint[])",
			"delete from xhsky_c_job_log where run_id in(select id from xhsky_c_job_run where instance_id=any($1::bigint[]))",
			"delete from xhsky_c_job_attempt where run_id in(select id from xhsky_c_job_run where instance_id=any($1::bigint[]))",
			"delete from xhsky_c_job_run where instance_id=any($1::bigint[])", "delete from sys_pinstance where id=any($1::bigint[])"} {
			if _, e = tx.Exec(ctx, q, instances); e != nil {
				t.Error(e)
				return
			}
		}
		for _, q := range []string{
			"delete from sys_message_addr where sys_message_id::text=any($1::text[])",
			"delete from sys_message where id::text=any($1::text[]) and source_message_id is not null",
			"delete from sys_message where id::text=any($1::text[])"} {
			if _, e = tx.Exec(ctx, q, ids); e != nil {
				t.Error(e)
				return
			}
		}
		_, _ = tx.Exec(ctx, `delete from xhsky_c_request where action='copy-send' and exists(
        select 1 from jsonb_array_elements(case when jsonb_typeof(response)='array' then response else '[]'::jsonb end) item
        where item->>'message_id'=any($1::text[]))`, ids)
		_, _ = tx.Exec(ctx, "delete from sys_notice2 where id=$1", notice)
		_, _ = tx.Exec(ctx, "delete from xhsky_c_request where response->>'message_id'=any($1::text[]) or response->>'status' is not null and key like 'Cnotice%'", ids)
		if e = tx.Commit(ctx); e != nil {
			t.Error(e)
		}
	})
}
func TestNoticeSubmitGenerationLocalDeliveryAndCopyAll(t *testing.T) {
	db := migratedDB(t)
	s := NewService(db)
	sub := Subject{UserID: 1, TenantID: 1, OrgID: 1}
	ctx := context.Background()
	sender := &fakeSender{fail: "local:fail"}
	s.Sender = sender
	created, e := s.Save(ctx, sub, "sys_notice2", 0, map[string]any{
		"msgtype": "sms", "title": "本地短信测试", "recipients": `{"addresses":["local:a","local:a","local:fail"]}`, "description": "body",
	})
	if e != nil {
		t.Fatal(e)
	}
	notice := integer(created["id"])
	cleanupMessages(t, db, notice)
	if _, e = s.NoticeAction(ctx, sub, notice, 1, "submit", fmt.Sprint("Cnotice", notice)); e != nil {
		t.Fatal(e)
	}
	var count int
	_ = db.QueryRow(ctx, "select count(*) from sys_message where notice_id=$1", notice).Scan(&count)
	if count != 0 {
		t.Fatal("submit sent immediately")
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- s.GenerateDue(ctx) }()
	}
	wg.Wait()
	for range 2 {
		if e = <-errs; e != nil {
			t.Fatal(e)
		}
	}
	var message, version int64
	_ = db.QueryRow(ctx, "select id,version from sys_message where notice_id=$1", notice).Scan(&message, &version)
	if message == 0 {
		t.Fatal("no generated message")
	}
	if _, e = s.RunOnce(ctx, "sms-worker"); e != nil {
		t.Fatal(e)
	}
	var state string
	var success int
	_ = db.QueryRow(ctx, "select state,success_cnt,version from sys_message where id=$1", message).Scan(&state, &success, &version)
	if state != "5" || success != 1 || sender.calls.Load() != 2 {
		t.Fatal("partial/duplicate delivery incorrect", state, success, sender.calls.Load())
	}
	if _, e = s.NoticeAction(ctx, sub, notice, 3, "unsubmit", "Cnotice-unsubmit"); e == nil {
		t.Fatal("handled notice unsubmitted")
	}
	s.Sender = RecordingSender{}
	copies, e := s.CopyMessages(ctx, sub, []int64{message}, []int64{version}, fmt.Sprint("Ccopy", notice, "-", time.Now().UnixNano()))
	if e != nil {
		t.Fatal(e)
	}
	copyID := integer(copies[0]["message_id"])
	_ = db.QueryRow(ctx, "select count(*) from sys_message_addr where sys_message_id=$1", copyID).Scan(&count)
	if count != 3 {
		t.Fatal("copy omitted already sent addresses")
	}
	if _, e = s.RunOnce(ctx, "sms-worker"); e != nil {
		t.Fatal(e)
	}
	_ = db.QueryRow(ctx, "select state,success_cnt from sys_message where id=$1", copyID).Scan(&state, &success)
	if state != "2" || success != 2 {
		t.Fatal("local recording projection", state, success)
	}
	_ = db.QueryRow(ctx, "select state from sys_message where id=$1", message).Scan(&state)
	if state != "5" {
		t.Fatal("copy rewrote source history")
	}
}

func TestCalendarRetainsDateParameterValidation(t *testing.T) {
	for _, parameter := range []bool{false, true} {
		for _, value := range []string{"2024-02-29", "2026-11-17"} {
			if err := validateTyped("D", value, true, 255, parameter); err != nil {
				t.Fatal(value, err)
			}
		}
		for _, value := range []string{"2023-02-29", "2024-02-30", "20240229"} {
			if err := validateTyped("D", value, true, 255, parameter); err == nil {
				t.Fatal("invalid date accepted", value)
			}
		}
	}
}

func TestCalendarRetainsStoredDateParameter(t *testing.T) {
	db := migratedDB(t)
	s := NewService(db)
	ctx := context.Background()
	sub := Subject{UserID: 1, TenantID: 1, OrgID: 1}
	name := fmt.Sprint("Q4Date", time.Now().UnixNano())
	row, err := s.Save(ctx, sub, "sys_param", 0, map[string]any{"name": name, "description": "日期参数回归", "valuetype": "D",
		"parmtype": "本地", "valuelist": "不限制", "description_dis": "不限制", "defaultvalue": "2024-02-29", "value": "2024-02-29", "is_show": "Y"})
	if err != nil {
		t.Fatal(err)
	}
	id := integer(row["id"])
	t.Cleanup(func() { _, _ = db.Exec(ctx, "delete from sys_param where id=$1", id) })
	value, err := s.ResolveParameter(ctx, sub, name, "")
	if err != nil || value != "2024-02-29" {
		t.Fatal(value, err)
	}
	if _, err = s.Save(ctx, sub, "sys_v_param", id, map[string]any{"version": integer(row["version"]), "value": "2023-02-29"}); err == nil {
		t.Fatal("invalid stored date accepted")
	}
	value, err = s.ResolveParameter(ctx, sub, name, "")
	if err != nil || value != "2024-02-29" {
		t.Fatal("failed write changed date", value, err)
	}
}
