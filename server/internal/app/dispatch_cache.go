package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/rediscache"
	"xh-sky/server/internal/security"
)

// 分发数据 (SYS_TABLE.ISDISPATCHABLE, DISP_COLUMN_ID) as a Redis data cache (user decision
// 2026-11-14, migration 0846). A change of a dispatchable table is queued in the same
// transaction; RunDispatch (the worker) writes it to Redis:
//
//	xhsky:dispatch:<database>:<table>:<id>                 the record as JSON
//	xhsky:dispatch:<database>:<table>:by:<dispatch value>  ids per 分发依据字段 value ("_" without one)
//
// The database name keeps the trial, test and E2E databases apart in one Redis.

const dispatchPrefix = "xhsky:dispatch:"

// queueDispatch records a saved ('S') or deleted ('D') row of a dispatchable table.
func (a *App) queueDispatch(r *http.Request, tx pgx.Tx, table string, id int64, op string) error {
	var on bool
	if err := tx.QueryRow(r.Context(), `select coalesce(isdispatchable,'N')='Y' from xhsky_meta_runtime.sys_table where lower(name)=$1`, table).
		Scan(&on); err != nil && err != pgx.ErrNoRows {
		return err
	}
	if !on {
		return nil
	}
	_, err := tx.Exec(r.Context(), "insert into xhsky_legacy.dispatch_outbox(table_name,record_id,op) values($1,$2,$3)", table, id, op)
	return err
}

// RunDispatch drains the queue into Redis until ctx ends.
func (a *App) RunDispatch(ctx context.Context) error {
	var client *rediscache.Client
	defer func() {
		if client != nil {
			client.Close()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Second):
		}
		if client == nil {
			c, err := rediscache.Dial(ctx, rediscache.Addr())
			if err != nil {
				continue // Redis down: the queue waits
			}
			client = c
		}
		if err := a.drainDispatch(ctx, client, ""); err != nil {
			log.Printf("dispatch cache: %v", err)
			client.Close()
			client = nil
		}
	}
}

type dispatchItem struct {
	id, record int64
	table, op  string
}

func (a *App) drainDispatch(ctx context.Context, client *rediscache.Client, prefix string) error {
	tx, err := security.BeginPolicy(ctx, a.DB, false)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if prefix == "" {
		var database string
		if err = tx.QueryRow(ctx, "select current_database()").Scan(&database); err != nil {
			return err
		}
		prefix = dispatchPrefix + database + ":"
	}
	rows, err := tx.Query(ctx, `select id,table_name,record_id,op from xhsky_legacy.dispatch_outbox
 order by id limit 200 for update skip locked`)
	if err != nil {
		return err
	}
	items := []dispatchItem{}
	for rows.Next() {
		var it dispatchItem
		if err = rows.Scan(&it.id, &it.table, &it.record, &it.op); err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	rows.Close()
	if err = rows.Err(); err != nil || len(items) == 0 {
		return err
	}
	for _, it := range items {
		if err = a.dispatchOne(ctx, tx, client, prefix, it); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "delete from xhsky_legacy.dispatch_outbox where id=$1", it.id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (a *App) dispatchOne(ctx context.Context, tx pgx.Tx, client *rediscache.Client, prefix string, it dispatchItem) error {
	key := fmt.Sprintf("%s%s:%d", prefix, it.table, it.record)
	index := func(value string) string { return prefix + it.table + ":by:" + value }
	var old *string
	if err := tx.QueryRow(ctx, "select disp_value from xhsky_legacy.dispatch_state where table_name=$1 and record_id=$2",
		it.table, it.record).Scan(&old); err != nil && err != pgx.ErrNoRows {
		return err
	}
	var raw []byte
	registry, err := meta.TransactionRegistry(ctx, tx)
	if err != nil {
		return err
	}
	if it.op == "S" && registry.HasTable(it.table) {
		err := tx.QueryRow(ctx, "select row_to_json(t) from "+meta.Quote(registry.Storage(it.table))+" t where id=$1", it.record).Scan(&raw)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
	}
	if raw == nil { // deleted (or no longer readable): remove from the cache
		if old != nil {
			if _, err := client.Do("SREM", index(*old), fmt.Sprint(it.record)); err != nil {
				return err
			}
		}
		if _, err := client.Do("DEL", key); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "delete from xhsky_legacy.dispatch_state where table_name=$1 and record_id=$2", it.table, it.record)
		return err
	}
	value := "_"
	var column string
	if err := tx.QueryRow(ctx, `select coalesce(lower(c.dbname),'') from xhsky_meta_runtime.sys_table t left
 join xhsky_meta_runtime.sys_column c on c.id=t.disp_column_id
 where lower(t.name)=$1`, it.table).Scan(&column); err != nil && err != pgx.ErrNoRows {
		return err
	}
	if column != "" {
		var row map[string]any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber() // ids stay as written, not as floats
		if decoder.Decode(&row) == nil && row[column] != nil {
			value = fmt.Sprint(row[column])
		}
	}
	if _, err := client.Do("SET", key, string(raw)); err != nil {
		return err
	}
	if old != nil && *old != value {
		if _, err := client.Do("SREM", index(*old), fmt.Sprint(it.record)); err != nil {
			return err
		}
	}
	if _, err := client.Do("SADD", index(value), fmt.Sprint(it.record)); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `insert into xhsky_legacy.dispatch_state(table_name,record_id,disp_value) values($1,$2,$3)
 on conflict(table_name,record_id) do update set disp_value=excluded.disp_value`, it.table, it.record, value)
	return err
}
