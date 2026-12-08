package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/url"
	"testing"
	"time"
	"xh-sky/server/internal/listops"
)

func TestReferenceConditionsAndAssociationDifference(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	prefix := fmt.Sprintf("W-association-%d-", time.Now().UnixNano())
	var column int64
	var oldType *string
	if err := c.db.QueryRow(ctx, `select id,displaytype from sys_column where id=23984`).Scan(&column, &oldType); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(ctx, "update sys_column set displaytype='popup-multi' where id=$1", column); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_column set displaytype=$2 where id=$1", column, oldType)
	})
	targets := []int64{}
	rows, err := c.db.Query(ctx, `insert into sys_subsystem(name,isactive) select $1||n,'Y' from generate_series(1,1002) n returning id`, prefix)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		targets = append(targets, id)
	}
	rows.Close()
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from sys_subsystem where name like $1", prefix+"%") })
	selection := func(ids []int64, revision int64) map[string]any {
		return map[string]any{"ids": ids, "_revision": revision}
	}
	id := c.create("sys_tablecategory", map[string]any{"name": prefix + "owner", "sys_subsystem_id": selection(targets[:2], 0)})
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from w_reference_set where column_id=$1 and owner_id=$2", column, id)
	})
	read := func() map[string]any {
		var row map[string]any
		c.json("GET", "/data/sys_tablecategory/"+id, nil, 200, &row)
		return row
	}
	value := read()["sys_subsystem_id"].(map[string]any)
	if len(value["ids"].([]any)) != 2 || number(value["_revision"]) != 1 {
		t.Fatal(value)
	}

	plan := c.plan("sys_tablecategory", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{id}}})
	draft := plan.Rows[0].Draft
	draft["name"] = prefix + "copy"
	copied := c.execute(plan, listops.ExecuteRequest{Key: "w-reference-copy-1", Rows: []map[string]any{draft}})
	if copied.Succeeded != 1 || copied.Failed != 0 {
		t.Fatal(copied)
	}
	copyID := copied.Rows[0].ID
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from w_reference_set where column_id=$1 and owner_id=$2", column, copyID)
		_, _ = c.db.Exec(ctx, "delete from sys_tablecategory where id=$1", copyID)
	})
	var copyRow map[string]any
	c.json("GET", "/data/sys_tablecategory/"+copyID, nil, 200, &copyRow)
	copyValue := copyRow["sys_subsystem_id"].(map[string]any)
	if len(copyValue["ids"].([]any)) != 2 || number(copyValue["_revision"]) != 1 {
		t.Fatal(copyValue)
	}
	c.json("DELETE", "/data/sys_tablecategory/"+copyID, nil, 200, nil)
	c.json("DELETE", "/data/sys_tablecategory/"+copyID, nil, 403, nil)
	var retained string
	if err = c.db.QueryRow(ctx, "select xmin::text from w_reference_link where column_id=$1 and owner_id=$2 and target_id=$3",
		column, id, targets[1]).Scan(&retained); err != nil {
		t.Fatal(err)
	}
	c.json("PATCH", "/data/sys_tablecategory/"+id, map[string]any{"sys_subsystem_id": selection(targets[1:3], 1)}, 200, nil)
	var after string
	if err = c.db.QueryRow(ctx, "select xmin::text from w_reference_link where column_id=$1 and owner_id=$2 and target_id=$3",
		column, id, targets[1]).Scan(&after); err != nil || after != retained {
		t.Fatal("retained link rewritten", err, after, retained)
	}
	c.json("PATCH", "/data/sys_tablecategory/"+id, map[string]any{"name": "must rollback", "sys_subsystem_id": selection(targets[:1], 1)}, 409, nil)
	if read()["name"] != prefix+"owner" {
		t.Fatal("stale association mutation did not roll back parent")
	}
	c.json("PATCH", "/data/sys_tablecategory/"+id, map[string]any{"sys_subsystem_id": selection([]int64{999999999}, 2)}, 422, nil)
	c.json("DELETE", fmt.Sprintf("/data/sys_subsystem/%d", targets[1]), nil, 409, nil)
	// Stored conditions cover more than 500 records; a later ID exclusion and
	// inclusion override one another without enumerating the broad condition.
	rules := []any{map[string]any{"filter": map[string]any{"name": prefix}}, map[string]any{"ids": targets[:1], "exclude": true}}
	var preview struct {
		Included    int64   `json:"included"`
		Excluded    int64   `json:"excluded"`
		IDs         []int64 `json:"ids"`
		ExcludedIDs []int64 `json:"excluded_ids"`
	}
	previewURL := "/references/14443/selection-preview?source_table=sys_tablecategory&source_field=sys_subsystem_id"
	c.json("POST", previewURL, map[string]any{"rules": rules, "candidates": targets[:3]}, 200, &preview)
	if preview.Included != 1001 || preview.Excluded != 1 || len(preview.IDs) != 2 || len(preview.ExcludedIDs) != 1 {
		t.Fatal("preview disagrees with rules", preview)
	}
	lastInclude := append(append([]any{}, rules...), map[string]any{"ids": targets[:1]})
	c.json("POST", previewURL, map[string]any{"rules": lastInclude, "candidates": targets[:3]}, 200, &preview)
	if preview.Included != 1002 || preview.Excluded != 0 || len(preview.IDs) != 3 {
		t.Fatal("last include did not override exclusion", preview)
	}
	c.json("PATCH", "/data/sys_tablecategory/"+id, map[string]any{"sys_subsystem_id": map[string]any{"rules": rules, "_revision": 2}}, 200, nil)
	value = read()["sys_subsystem_id"].(map[string]any)
	if len(value["ids"].([]any)) != 1001 {
		t.Fatal("condition selection", len(value["ids"].([]any)))
	}
	// Query conditions are compiled under the target read scope, not interpolated.
	query := func(rules []any, status int) int64 {
		raw, _ := json.Marshal(map[string]any{"sys_subsystem_id": map[string]any{"ids": []int{}, "rules": rules}})
		var out struct {
			Total int64 `json:"total"`
		}
		c.json("GET", "/data/sys_tablecategory?filter="+url.QueryEscape(string(raw)), nil, status, &out)
		return out.Total
	}
	if query([]any{map[string]any{"filter": map[string]any{"name": prefix}}}, 200) != 1 {
		t.Fatal("condition query missed owner")
	}
	if query([]any{map[string]any{"filter": map[string]any{"name": "';drop table sys_subsystem;--"}}}, 200) != 0 {
		t.Fatal("unescaped condition")
	}
	query([]any{map[string]any{"filter": map[string]any{"unpublished": "x"}}}, 400)
	query([]any{map[string]any{"filter": map[string]any{"id": map[string]any{"rules": []any{}}}}}, 400)
	query([]any{map[string]any{"ids": []int64{targets[0]}}, "invalid"}, 400)
	var oldTargetFilter *string
	if err = c.db.QueryRow(ctx, "select filter from sys_table where id=14443").Scan(&oldTargetFilter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_table set filter=$1 where id=14443", oldTargetFilter) })
	if _, err = c.db.Exec(ctx, `update sys_table set filter='{"kind":"false"}' where id=14443`); err != nil {
		t.Fatal(err)
	}
	if query([]any{map[string]any{"filter": map[string]any{"name": prefix}}}, 200) != 0 {
		t.Fatal("condition bypassed target read scope")
	}
	if query([]any{map[string]any{"ids": targets[:3]}}, 200) != 0 {
		t.Fatal("explicit IDs bypassed target read scope")
	}
	c.json("POST", previewURL, map[string]any{"rules": rules, "candidates": targets[:3]}, 200, &preview)
	if preview.Included != 0 || preview.Excluded != 0 || len(preview.IDs) != 0 {
		t.Fatal("preview leaked forbidden targets", preview)
	}
	if len(read()["sys_subsystem_id"].(map[string]any)["ids"].([]any)) != 0 {
		t.Fatal("hidden IDs leaked")
	}
	c.json("PATCH", "/data/sys_tablecategory/"+id, map[string]any{"sys_subsystem_id": selection([]int64{}, 3)}, 403, nil)
	if _, err = c.db.Exec(ctx, "update sys_table set filter=$1 where id=14443", oldTargetFilter); err != nil {
		t.Fatal(err)
	}
	// Both requests read revision 3: the parent lock serializes their writes,
	// and the association revision rejects the second instead of losing edits.
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() {
			results <- c.send("PATCH", "/data/sys_tablecategory/"+id,
				map[string]any{"sys_subsystem_id": selection(targets[1:], 3)}).Code
		}()
	}
	first, second := <-results, <-results
	if !((first == 200 && second == 409) || (first == 409 && second == 200)) {
		t.Fatal("concurrent revisions", first, second)
	}
	c.app.MutationHook = func(_ context.Context, _ pgx.Tx, event MutationEvent) error {
		if event.Table == "sys_tablecategory" && event.Stage == "AM" {
			return fmt.Errorf("W injected transaction failure")
		}
		return nil
	}
	failed := c.send("PATCH", "/data/sys_tablecategory/"+id, map[string]any{"name": "rollback links", "sys_subsystem_id": selection(targets[:1], 4)})
	c.app.MutationHook = nil
	if failed.Code != 500 {
		t.Fatal(failed.Code, failed.Body.String())
	}
	value = read()["sys_subsystem_id"].(map[string]any)
	if number(value["_revision"]) != 4 || len(value["ids"].([]any)) != 1001 {
		t.Fatal("transaction did not restore links and revision", value)
	}
	var history struct {
		Total int64 `json:"total"`
	}
	c.json("GET", "/data/sys_tablecategory/"+id+"/logs", nil, 200, &history)
	if history.Total != 4 {
		t.Fatal("only committed mutations must be logged", history.Total)
	}
	// Fixed source filters are enforced for every selected ID, not just the first.
	if _, err = c.db.Exec(ctx, "update sys_column set filter=$2 where id=$1", column, fmt.Sprintf("SYS_SUBSYSTEM.ID=%d", targets[0])); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_column set filter=null where id=$1", column) })
	c.json("PATCH", "/data/sys_tablecategory/"+id, map[string]any{"sys_subsystem_id": selection(targets[:2], 4)}, 422, nil)
	if len(read()["sys_subsystem_id"].(map[string]any)["ids"].([]any)) != 1001 {
		t.Fatal("fixed-filter rejection changed associations")
	}
}
