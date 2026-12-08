package workflow

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// AfterSave models the phase AC/AM + parent AM boundary in the same transaction.
func AfterSave(ctx context.Context, tx pgx.Tx, table string, id, actor int64) error {
	if !IsDefinition(table) || table == "au_process_tpl" {
		return nil
	}
	pid := id
	switch table {
	case "au_phase":
		if err := tx.QueryRow(ctx, "select au_process_id from au_phase where id=$1", id).Scan(&pid); err != nil {
			return err
		}
	case "au_phase_user":
		var phaseID int64
		if err := tx.QueryRow(ctx, "select au_phase_id from au_phase_user where id=$1", id).Scan(&phaseID); err != nil {
			return err
		}
		phase, err := readRow(ctx, tx, "au_phase", phaseID, true)
		if err != nil {
			return err
		}
		if err = Validate(ctx, tx, "au_phase", phase); err != nil {
			return err
		}
		pid = intValue(phase["au_process_id"])
	}
	return snapshot(ctx, tx, pid, actor, table != "au_process")
}
func snapshot(ctx context.Context, tx pgx.Tx, pid, actor int64, bump bool) error {
	increment := 0
	if bump {
		increment = 1
	}
	if _, err := tx.Exec(ctx, `update au_process set tot_phases=(select count(*) from au_phase where au_process_id=$1 and isactive='Y'),
  version=version+$2,modifierid=$3,modifieddate=now() where id=$1`, pid, increment, actor); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, revisionSQL, pid, actor)
	return err
}

const definitionJSON = `jsonb_build_object('process',to_jsonb(p),'phases',
 coalesce((select jsonb_agg(to_jsonb(h) || jsonb_build_object('users',
  coalesce((select jsonb_agg(to_jsonb(u) order by u.id) from au_phase_user u where u.au_phase_id=h.id),'[]'::jsonb)) order by h.orderno,h.id)
 from au_phase h where h.au_process_id=p.id),'[]'::jsonb))`
const revisionSQL = `insert into au_definition_revision(process_id,version,actor_id,snapshot)
 select p.id,p.version,$2,` + definitionJSON + ` from au_process p where p.id=$1`

// DeleteDefinition preserves terminal history and refuses any live process.
// It returns an explicit effect so the UI cannot call archival a physical delete.
func DeleteDefinition(ctx context.Context, tx pgx.Tx, table string, id, actor int64) (string, error) {
	row, err := readRow(ctx, tx, table, id, false)
	if err != nil {
		return "", err
	}
	if err = lockParent(ctx, tx, table, row); err != nil {
		return "", err
	}
	row, err = readRow(ctx, tx, table, id, true)
	if err != nil {
		return "", err
	}
	pid := id
	switch table {
	case "au_phase":
		pid = intValue(row["au_process_id"])
	case "au_phase_user":
		if err = tx.QueryRow(ctx, "select au_process_id from au_phase where id=$1", intValue(row["au_phase_id"])).Scan(&pid); err != nil {
			return "", err
		}
	case "au_process_tpl":
		return "", &Error{403, "快速工作流定义不允许删除", ""}
	}
	var waiting, history bool
	if err = tx.QueryRow(ctx, `select exists(select 1 from au_phaseinstance where au_process_id=$1 and state='W'),
  exists(select 1 from au_phaseinstance where au_process_id=$1)`, pid).Scan(&waiting, &history); err != nil {
		return "", err
	}
	if waiting {
		return "", conflict("发现该工作流下仍在审核中的单据，请等待单据审核完毕")
	}
	if history {
		if table != "au_process" {
			return "", conflict("阶段已有运行历史，请停用定义以保留记录")
		}
		if _, err = tx.Exec(ctx, `update au_process set isactive='N',archived_at=now(),version=version+1 where id=$1`, id); err != nil {
			return "", err
		}
		return "archived", snapshot(ctx, tx, pid, actor, false)
	}
	if table == "au_phase_user" {
		phase, err := readRow(ctx, tx, "au_phase", intValue(row["au_phase_id"]), true)
		if err != nil {
			return "", err
		}
		if err = Validate(ctx, tx, "au_phase", phase); err != nil {
			return "", err
		}
	}
	if table == "au_process" || table == "au_phase" {
		phases := []int64{id}
		if table == "au_process" {
			phases, err = authorizedChildren(ctx, tx, actor, "au_phase", "au_process_id", []int64{id})
			if err != nil {
				return "", err
			}
		}
		users, err := authorizedChildren(ctx, tx, actor, "au_phase_user", "au_phase_id", phases)
		if err != nil {
			return "", err
		}
		if _, err = tx.Exec(ctx, "delete from au_phase_user where id=any($1)", users); err != nil {
			return "", err
		}
		if table == "au_process" {
			if _, err = tx.Exec(ctx, "delete from au_phase where id=any($1)", phases); err != nil {
				return "", err
			}
		}
	}
	switch table {
	case "au_process":
		_, err = tx.Exec(ctx, "delete from au_process where id=$1", id)
	case "au_phase":
		_, err = tx.Exec(ctx, "delete from au_phase where id=$1", id)
	case "au_phase_user":
		_, err = tx.Exec(ctx, "delete from au_phase_user where id=$1", id)
	}
	if err != nil {
		return "", err
	}
	if table != "au_process" {
		err = snapshot(ctx, tx, pid, actor, true)
	}
	return "deleted", err
}

func authorizedChildren(ctx context.Context, tx pgx.Tx, actor int64, table, parent string, parents []int64) ([]int64, error) {
	rows, err := tx.Query(ctx, "select id from "+table+" where "+parent+"=any($1) order by id for update", parents)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if err = authorize(ctx, tx, actor, table, "D", id); err != nil {
			return nil, err
		}
	}
	return ids, nil
}
