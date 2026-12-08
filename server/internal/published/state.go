package published

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

// Execution state survives deletion of a draft definition. Only these explicitly
// volatile columns are mirrored; no configuration flows through the state tables.
// Keeping the public receipt columns synchronized preserves administration views.
func installState(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "create schema if not exists xhsky_meta_state"); err != nil {
		return err
	}
	for _, table := range []string{"sys_sequence", "sys_processqueue"} {
		cols := meta.VolatileConfigurationColumns(table)
		keys := []string{"id"}
		assignments := []string{}
		for _, col := range cols {
			keys = append(keys, meta.Quote(col))
			assignments = append(assignments, meta.Quote(col)+"=excluded."+meta.Quote(col))
		}
		list := strings.Join(keys, ",")
		state := "xhsky_meta_state." + meta.Quote(table)
		draft := "public." + meta.Quote(table)
		if _, err := tx.Exec(ctx, "create table if not exists "+state+" as select "+list+" from "+draft+" with no data"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "create unique index if not exists "+meta.Quote(table+"_state_id")+" on "+state+" (id)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "insert into "+state+" select "+list+" from "+draft+" on conflict(id) do nothing"); err != nil {
			return err
		}
		newKeys := []string{}
		sets := []string{}
		for _, key := range keys {
			newKeys = append(newKeys, "new."+key)
		}
		for _, col := range cols {
			sets = append(sets, meta.Quote(col)+"=new."+meta.Quote(col))
		}
		fn := "xhsky_meta_state." + meta.Quote("sync_"+table)
		sql := `create or replace function ` + fn + `() returns trigger language plpgsql as $$ begin
   if pg_trigger_depth()>1 then return new; end if;
   if TG_TABLE_SCHEMA='public' then
    insert into ` + state + ` (` + list + `) values (` + strings.Join(newKeys, ",") + `) on conflict(id) do update set ` + strings.Join(assignments, ",") + `;
   else
    update ` + draft + ` set ` + strings.Join(sets, ",") + ` where id=new.id;
   end if;
   return new; end $$`
		if _, err := tx.Exec(ctx, sql); err != nil {
			return err
		}
		for _, target := range []string{draft, state} {
			if _, err := tx.Exec(ctx, "create or replace trigger xhsky_meta_state_sync after insert or update of "+strings.Join(keys[1:], ",")+
				" on "+target+" for each row execute function "+fn+"()"); err != nil {
				return err
			}
		}
	}
	// Runtime records retain the IDs from their published definitions. Draft FKs
	// would otherwise prevent executing a still-published, deleted definition.
	for _, table := range []string{"b_sequence_request", "sys_pinstance", "xhsky_c_job_cycle", "xhsky_c_job_run"} {
		rows, err := tx.Query(ctx, `select conname from pg_constraint where contype='f' and conrelid=to_regclass($1)
   and confrelid in('public.sys_sequence'::regclass,'public.sys_processqueue'::regclass,'public.sys_process'::regclass,'public.sys_param'::regclass)`, table)
		if err != nil {
			return err
		}
		names := []string{}
		for rows.Next() {
			var name string
			if err = rows.Scan(&name); err != nil {
				rows.Close()
				return err
			}
			names = append(names, name)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, name := range names {
			if _, err = tx.Exec(ctx, "alter table public."+meta.Quote(table)+" drop constraint "+meta.Quote(name)); err != nil {
				return err
			}
		}
	}
	return nil
}
