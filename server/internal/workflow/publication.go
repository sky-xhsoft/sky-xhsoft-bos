package workflow

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"strconv"
	"xh-sky/server/internal/published"
)

func init() {
	published.RegisterValidator(validatePublication)
	published.RegisterPreparer(preparePublication)
}

type publicationValidationKey struct{}

func validatePublication(ctx context.Context, tx pgx.Tx, snapshot published.Snapshot) ([]published.Issue, error) {
	issues := []published.Issue{}
	ctx = context.WithValue(ctx, publicationValidationKey{}, true)
	for _, table := range []string{"au_process", "au_phase", "au_phase_user", "au_process_tpl"} {
		for _, row := range snapshot[table] {
			if row["isactive"] != "Y" || row["archived_at"] != nil {
				continue
			}
			if err := Validate(ctx, tx, table, row); err != nil {
				field := fmt.Sprint(row["id"])
				if e, ok := err.(*Error); ok {
					field += " / " + e.Field
				}
				id, _ := strconv.ParseInt(fmt.Sprint(row["id"]), 10, 64)
				issues = append(issues, published.Issue{Table: table, Field: field, Reason: err.Error(), RecordTable: table, RecordID: id})
			}
		}
	}
	return issues, nil
}

// Migrations and SQL fixtures may change definitions without invoking AfterSave.
// Create immutable revisions inside the publication transaction; runtime never
// falls back to constructing a definition from mutable draft rows.
func preparePublication(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `select p.id,coalesce((select id from xhsky_user where id=p.modifierid),(select min(id) from xhsky_user)),r.id is not null
 from au_process p left join au_definition_revision r on r.process_id=p.id and r.version=p.version
 where p.isactive='Y' and p.archived_at is null and (r.id is null or r.snapshot<>`+definitionJSON+`) order by p.id`)
	if err != nil {
		return err
	}
	type pending struct {
		id    int64
		actor *int64
		bump  bool
	}
	items := []pending{}
	for rows.Next() {
		var v pending
		if err = rows.Scan(&v.id, &v.actor, &v.bump); err != nil {
			rows.Close()
			return err
		}
		items = append(items, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, v := range items {
		if v.actor == nil {
			continue
		}
		if err = snapshot(ctx, tx, v.id, *v.actor, v.bump); err != nil {
			return err
		}
	}
	return nil
}
