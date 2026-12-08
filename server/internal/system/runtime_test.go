package system

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"xh-sky/server/internal/testutil"
)

var testCounter atomic.Int64

type jobFixture struct {
	db                      *pgxpool.Pool
	s                       *Service
	queue, process, trigger int64
	sub                     Subject
	key                     string
}

func fixtureJobs(t *testing.T, spec HandlerSpec, h LocalHandler) *jobFixture {
	t.Helper()
	db := migratedDB(t)
	s := NewService(db)
	s.Lease = 300 * time.Millisecond
	s.RetryDelay = 15 * time.Millisecond
	prefix := fmt.Sprintf("Ctest%d", time.Now().UnixNano()%1000000000+testCounter.Add(1))
	spec.Key = prefix
	spec.Version = "1"
	if spec.Timeout == 0 {
		spec.Timeout = time.Second
	}
	if spec.MaxAttempts == 0 {
		spec.MaxAttempts = 1
	}
	if err := s.RegisterLocal(spec, h); err != nil {
		t.Fatal(err)
	}
	f := &jobFixture{db: db, s: s, sub: Subject{TenantID: 1, OrgID: 1, UserID: 1}, key: prefix}
	ctx := context.Background()
	// Claim takes any due queue. Other packages' tests leave queued runs nobody processes in
	// the test database (e.g. WORKFLOW_TIMEOUT runs whose deadline passes days later); remove
	// claimable leftovers outside the C test queues so the claims here reach this fixture.
	for _, query := range []string{
		"delete from xhsky_c_job_log where run_id in(select id from xhsky_c_job_run where %s)",
		"delete from xhsky_c_job_attempt where run_id in(select id from xhsky_c_job_run where %s)",
		"delete from xhsky_c_job_run where %s",
	} {
		foreign := "status in('queued','retry_wait','running') and queue_id in(select id from sys_processqueue where name not like 'Ctest%%')"
		if _, e := db.Exec(ctx, fmt.Sprintf(query, foreign)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := db.Exec(ctx, "update sys_processqueue set lease_owner=null,lease_until=null where name not like 'Ctest%' and lease_until<now()"); e != nil {
		t.Fatal(e)
	}
	err := s.transact(ctx, func(tx pgx.Tx) error {
		if e := tx.QueryRow(ctx, "insert into sys_trigger(name,cron,timezone) values($1,'* * * * * ?','UTC') returning id", prefix).Scan(&f.trigger); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, "insert into sys_processqueue(name,proctype,sys_trigger_id,max_procs) values($1,'O',$2,-1) returning id",
			prefix, f.trigger).Scan(&f.queue); e != nil {
			return e
		}
		return tx.QueryRow(ctx, "insert into sys_process(name,handler_key,handler_version) values($1::text,$1::text,'1') returning id", prefix).Scan(&f.process)
	})
	if err != nil {
		t.Fatal(err)
	}
	// Test definitions follow the same explicit draft-to-runtime publication as users.
	testutil.PublishMetadata(t, db)
	t.Cleanup(func() {
		_, e := db.Exec(context.Background(), `
 delete from sys_pinstance_log where sys_pinstance_id in(select id from sys_pinstance where sys_process_id=$1);
 `, f.process)
		if e != nil {
			t.Error(e)
		}
		for _, query := range []string{
			"delete from xhsky_c_job_log where run_id in(select id from xhsky_c_job_run where queue_id=$1)",
			"delete from xhsky_c_job_attempt where run_id in(select id from xhsky_c_job_run where queue_id=$1)",
			"delete from xhsky_c_job_run where queue_id=$1", "delete from xhsky_c_job_cycle where queue_id=$1",
			"delete from sys_pinstance_para where sys_pinstance_id in(select id from sys_pinstance where sys_processqueue_id=$1)",
			"delete from sys_pinstance where sys_processqueue_id=$1", "delete from sys_processqueue where id=$1"} {
			if _, e = db.Exec(context.Background(), query, f.queue); e != nil {
				t.Error(e)
			}
		}
		_, e = db.Exec(context.Background(), "delete from sys_process_para where sys_process_id=$1", f.process)
		if e != nil {
			t.Error(e)
		}
		_, e = db.Exec(context.Background(), "delete from sys_process where id=$1", f.process)
		if e != nil {
			t.Error(e)
		}
		_, e = db.Exec(context.Background(), "delete from sys_trigger where id=$1", f.trigger)
		if e != nil {
			t.Error(e)
		}
		_, _ = db.Exec(context.Background(), "delete from xhsky_c_request where key like $1", prefix+"%")
		testutil.PublishMetadata(t, db)
	})
	return f
}
func (f *jobFixture) enqueue(t *testing.T, params map[string]any, key string) RunRef {
	t.Helper()
	var ref RunRef
	err := f.s.transact(context.Background(), func(tx pgx.Tx) error {
		var err error
		ref, err = f.s.EnqueueTx(context.Background(), tx, EnqueueRequest{Subject: f.sub, QueueID: f.queue, HandlerKey: f.key, HandlerVersion: "1",
			Params: bodyJSON(params), IdempotencyKey: f.key + key})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return ref
}
func runUntil(t *testing.T, f *jobFixture, count int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		_, err := f.s.RunOnce(ctx, "test-worker")
		if err != nil {
			t.Fatal(err)
		}
		var completed int
		err = f.db.QueryRow(ctx, "select count(*) from xhsky_c_job_run where queue_id=$1 and status in('succeeded','failed','timed_out','cancelled','unknown')",
			f.queue).Scan(&completed)
		if err != nil {
			t.Fatal(err)
		}
		if completed == count {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("worker did not finish")
}
func statusRun(t *testing.T, f *jobFixture, id string) string {
	t.Helper()
	var state string
	if err := f.db.QueryRow(context.Background(), "select status from xhsky_c_job_run where id=$1", id).Scan(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestEnqueueIdempotencyAndBusinessFailureRollback(t *testing.T) {
	var effects atomic.Int64
	f := fixtureJobs(t, HandlerSpec{}, handlerFunc(func(ctx context.Context, tx pgx.Tx, rc RunContext) (JobResult, error) {
		effects.Add(1)
		_, e := tx.Exec(ctx, "insert into sys_param(sys_client_id,name,value) values(1,$1,'test')", "probe"+rc.RunID)
		if e != nil {
			return JobResult{}, e
		}
		_ = rc.Logger.Append(ctx, "error", "password=secret-value phone=13812345678")
		return JobResult{}, errors.New("controlled failure")
	}))
	one := f.enqueue(t, map[string]any{"value": "1"}, "one")
	two := f.enqueue(t, map[string]any{"value": "1"}, "one")
	if one.RunID != two.RunID {
		t.Fatal("idempotency created another run")
	}
	var count int
	_ = f.db.QueryRow(context.Background(), "select count(*) from sys_pinstance where sys_process_id=$1", f.process).Scan(&count)
	if count != 1 {
		t.Fatal("idempotency left speculative instances", count)
	}
	err := f.s.transact(context.Background(), func(tx pgx.Tx) error {
		_, e := f.s.EnqueueTx(context.Background(), tx, EnqueueRequest{Subject: f.sub, QueueID: f.queue,
			HandlerKey: f.key, HandlerVersion: "1", Params: bodyJSON(map[string]any{"value": "different"}), IdempotencyKey: f.key + "one"})
		return e
	})
	if err == nil {
		t.Fatal("same key accepted different body")
	}
	runUntil(t, f, 1)
	if statusRun(t, f, one.RunID) != "failed" || effects.Load() != 1 {
		t.Fatal("failure projection")
	}
	_ = f.db.QueryRow(context.Background(), "select count(*) from sys_param where name=$1", "probe"+one.RunID).Scan(&count)
	if count != 0 {
		t.Fatal("business error committed writes")
	}
	var legacy string
	var result int
	var logs string
	_ = f.db.QueryRow(context.Background(), "select i.state,i.result from sys_pinstance i join xhsky_c_job_run r on r.instance_id=i.id where r.id=$1",
		one.RunID).Scan(&legacy, &result)
	_ = f.db.QueryRow(context.Background(), "select string_agg(message,';') from xhsky_c_job_log where run_id=$1", one.RunID).Scan(&logs)
	if legacy != "M" || result != 1 || !strings.Contains(logs, "redacted") || strings.Contains(logs, "secret-value") || strings.Contains(logs, "13812345678") {
		t.Fatal("result/log isolation or redaction failed", legacy, result, logs)
	}
}
func TestWorkerTimeoutAndCancellation(t *testing.T) {
	started := make(chan struct{}, 1)
	f := fixtureJobs(t, HandlerSpec{Timeout: 40 * time.Millisecond}, handlerFunc(func(ctx context.Context, tx pgx.Tx, rc RunContext) (JobResult, error) {
		started <- struct{}{}
		<-ctx.Done()
		return JobResult{}, ctx.Err()
	}))
	first := f.enqueue(t, map[string]any{}, "timeout")
	runUntil(t, f, 1)
	if statusRun(t, f, first.RunID) != "timed_out" {
		t.Fatal("timeout must have distinct terminal state")
	}
	// A separate registered version with a long timeout is cancelled while executing.
	f.s.mu.Lock()
	reg := f.s.registry[f.key+"@1"]
	reg.spec.Timeout = time.Second
	f.s.registry[f.key+"@1"] = reg
	f.s.mu.Unlock()
	<-started
	second := f.enqueue(t, map[string]any{}, "cancel")
	done := make(chan error, 1)
	go func() { _, e := f.s.RunOnce(context.Background(), "cancel-worker"); done <- e }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("not started")
	}
	var version int64
	_ = f.db.QueryRow(context.Background(), "select version from xhsky_c_job_run where id=$1", second.RunID).Scan(&version)
	err := f.s.transact(context.Background(), func(tx pgx.Tx) error { return f.s.CancelTx(context.Background(), tx, f.sub, second.RunID, version) })
	if err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancel not observed")
	}
	if statusRun(t, f, second.RunID) != "cancelled" {
		t.Fatal("cancelled task returned success")
	}
	third := f.enqueue(t, map[string]any{}, "pending")
	err = f.s.transact(context.Background(), func(tx pgx.Tx) error { return f.s.CancelTx(context.Background(), tx, f.sub, third.RunID, 1) })
	if err != nil || statusRun(t, f, third.RunID) != "cancelled" {
		t.Fatal("pending cancellation", err)
	}
}
func TestRetryBudgetKeepsQueueOrder(t *testing.T) {
	var n atomic.Int64
	var order []string
	var mu sync.Mutex
	f := fixtureJobs(t, HandlerSpec{RetrySafe: true, MaxAttempts: 3}, handlerFunc(func(ctx context.Context, tx pgx.Tx, rc RunContext) (JobResult, error) {
		mu.Lock()
		order = append(order, rc.RunID)
		mu.Unlock()
		if n.Add(1) <= 2 {
			return JobResult{}, RetryableError{"temporary"}
		}
		return JobResult{Message: "done"}, nil
	}))
	one := f.enqueue(t, map[string]any{}, "first")
	two := f.enqueue(t, map[string]any{}, "second")
	runUntil(t, f, 2)
	if len(order) != 4 || order[0] != one.RunID || order[1] != one.RunID || order[2] != one.RunID || order[3] != two.RunID {
		t.Fatal("retry overtaken", order)
	}
	var count int
	_ = f.db.QueryRow(context.Background(), "select tot_count from sys_process where id=$1", f.process).Scan(&count)
	if count != 4 {
		t.Fatal("failed attempts missing from stats", count)
	}
}
func TestConcurrentClaimQueueSerialAndCrossQueueParallel(t *testing.T) {
	var inFlight [2]atomic.Int64
	var violations atomic.Int64
	var total atomic.Int64
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	h := handlerFunc(func(ctx context.Context, tx pgx.Tx, rc RunContext) (JobResult, error) {
		p, _ := decodeParams(rc.Params)
		index := int(integer(p["queue"]))
		if inFlight[index].Add(1) != 1 {
			violations.Add(1)
		}
		defer inFlight[index].Add(-1)
		if total.Add(1) <= 2 {
			started <- struct{}{}
			select {
			case <-release:
			case <-ctx.Done():
				return JobResult{}, ctx.Err()
			}
		}
		return JobResult{Message: "ok"}, nil
	})
	f := fixtureJobs(t, HandlerSpec{Timeout: 3 * time.Second}, h)
	other := fixtureJobs(t, HandlerSpec{Timeout: 3 * time.Second}, h)
	// Workers on independent Service instances share only PostgreSQL state.
	second := NewService(f.db)
	second.Lease = f.s.Lease
	for _, source := range []*jobFixture{f, other} {
		reg, _ := source.s.resolve(source.key, "1")
		_ = second.RegisterLocal(reg.spec, h)
	}
	reg, _ := other.s.resolve(other.key, "1")
	_ = f.s.RegisterLocal(reg.spec, h)
	for i := 0; i < 6; i++ {
		f.enqueue(t, map[string]any{"queue": "0"}, fmt.Sprint(i))
		other.enqueue(t, map[string]any{"queue": "1"}, fmt.Sprint(i))
	}
	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	for i, s := range []*Service{f.s, second} {
		wg.Add(1)
		go func(i int, s *Service) {
			defer wg.Done()
			_, e := s.RunOnce(context.Background(), fmt.Sprint("node", i))
			errCh <- e
		}(i, s)
	}
	for range 2 {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("cross queues failed to overlap")
		}
	}
	close(release)
	wg.Wait()
	for range 2 {
		if e := <-errCh; e != nil {
			t.Fatal(e)
		}
	}
	for range 12 {
		if _, e := second.RunOnce(context.Background(), "node2"); e != nil {
			t.Fatal(e)
		}
	}
	if violations.Load() != 0 || total.Load() != 12 {
		t.Fatalf("duplicate/overlap: violations %d total %d", violations.Load(), total.Load())
	}
	var attempts int
	_ = f.db.QueryRow(context.Background(), `select count(*) from xhsky_c_job_attempt a join xhsky_c_job_run r on r.id=a.run_id
 where r.queue_id in($1,$2)`, f.queue, other.queue).Scan(&attempts)
	if attempts != 12 {
		t.Fatal("duplicate claim", attempts)
	}
}
func TestExpiredFenceAndUnsafeRecoveryUnknown(t *testing.T) {
	f := fixtureJobs(t, HandlerSpec{RetrySafe: true, MaxAttempts: 2}, handlerFunc(func(context.Context, pgx.Tx, RunContext) (JobResult, error) {
		return JobResult{Message: "done"}, nil
	}))
	run := f.enqueue(t, map[string]any{}, "fence")
	old, e := f.s.Claim(context.Background(), "old")
	if e != nil || old == nil {
		t.Fatal(e)
	}
	_, _ = f.db.Exec(context.Background(), "update sys_processqueue set lease_until=now()-interval '1 second' where id=$1", f.queue)
	_, e = f.s.Claim(context.Background(), "new")
	if e != nil {
		t.Fatal(e)
	}
	if e = f.s.Execute(context.Background(), "old", *old); e == nil {
		t.Fatal("expired worker committed")
	}
	runUntil(t, f, 1)
	if statusRun(t, f, run.RunID) != "succeeded" {
		t.Fatal("safe recovery failed")
	}
	unsafe := fixtureJobs(t, HandlerSpec{}, handlerFunc(func(context.Context, pgx.Tx, RunContext) (JobResult, error) { return JobResult{}, nil }))
	x := unsafe.enqueue(t, map[string]any{}, "unsafe")
	_, _ = unsafe.s.Claim(context.Background(), "lost")
	_, _ = unsafe.db.Exec(context.Background(), "update sys_processqueue set lease_until=now()-interval '1 second' where id=$1", unsafe.queue)
	_, e = unsafe.s.Claim(context.Background(), "new")
	if e != nil {
		t.Fatal(e)
	}
	if statusRun(t, unsafe, x.RunID) != "unknown" {
		t.Fatal("unsafe expired work was retried")
	}
	unsafe.enqueue(t, map[string]any{}, "behind")
	if c, e := unsafe.s.Claim(context.Background(), "blocked"); e != nil || c != nil {
		t.Fatal("unknown did not block queue", e)
	}
}
func TestTwoSchedulersCyclicOneTimeAndSnapshot(t *testing.T) {
	f := fixtureJobs(t, HandlerSpec{}, handlerFunc(func(ctx context.Context, tx pgx.Tx, rc RunContext) (JobResult, error) {
		if rc.CycleID == "" {
			t.Error("scheduled handler lost cycle identity")
		}
		return JobResult{Message: "ok"}, nil
	}))
	ctx := context.Background()
	instance, e := f.s.CreateInstance(ctx, f.sub, f.process, f.queue, 1, "same-record", map[string]any{}, f.key+"create")
	if e != nil {
		t.Fatal(e)
	}
	_, _ = f.db.Exec(ctx, "update sys_processqueue set proctype='C',enabled=true,next_fire_at=now()-interval '1 second' where id=$1", f.queue)
	testutil.PublishMetadata(t, f.db)
	_, _ = f.db.Exec(ctx, "update sys_pinstance set state='M' where id=$1", instance)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- f.s.Tick(ctx) }()
	}
	wg.Wait()
	for range 2 {
		if e = <-errs; e != nil {
			t.Fatal(e)
		}
	}
	var count int
	_ = f.db.QueryRow(ctx, "select count(*) from xhsky_c_job_run where queue_id=$1", f.queue).Scan(&count)
	if count != 1 {
		t.Fatal("same fire duplicated or C failed to include M", count)
	}
	runUntil(t, f, 1)
	_, _ = f.db.Exec(ctx, "update sys_processqueue set proctype='O',next_fire_at=now()-interval '500 milliseconds' where id=$1", f.queue)
	testutil.PublishMetadata(t, f.db)
	if e = f.s.Tick(ctx); e != nil {
		t.Fatal(e)
	}
	_ = f.db.QueryRow(ctx, "select count(*) from xhsky_c_job_run where queue_id=$1", f.queue).Scan(&count)
	if count != 1 {
		t.Fatal("one-time selected completed instance")
	}
}
func TestPolicyMismatchAndDurationWindow(t *testing.T) {
	f := fixtureJobs(t, HandlerSpec{Timeout: time.Second}, handlerFunc(func(ctx context.Context, tx pgx.Tx, rc RunContext) (JobResult, error) {
		time.Sleep(400 * time.Millisecond)
		return JobResult{Message: "ok"}, nil
	}))
	one := f.enqueue(t, map[string]any{}, "duration")
	_, _ = f.db.Exec(context.Background(), "update xhsky_c_job_run set deadline_at=now()+interval '300 milliseconds' where id=$1", one.RunID)
	runUntil(t, f, 1)
	if statusRun(t, f, one.RunID) != "succeeded" {
		t.Fatal("DURATION killed active handler")
	}
	two := f.enqueue(t, map[string]any{}, "late")
	_, _ = f.db.Exec(context.Background(), "update xhsky_c_job_run set deadline_at=now()-interval '1 second' where id=$1", two.RunID)
	runUntil(t, f, 2)
	if statusRun(t, f, two.RunID) != "cancelled" {
		t.Fatal("deadline did not stop next task")
	}
	three := f.enqueue(t, map[string]any{}, "policy")
	f.s.mu.Lock()
	reg := f.s.registry[f.key+"@1"]
	reg.spec.Timeout = 2 * time.Second
	f.s.registry[f.key+"@1"] = reg
	f.s.mu.Unlock()
	runUntil(t, f, 3)
	if statusRun(t, f, three.RunID) != "failed" {
		t.Fatal("mismatched handler spec ran")
	}
}
