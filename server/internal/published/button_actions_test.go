package published_test

import (
	"fmt"
	"slices"
	"testing"

	"xh-sky/server/internal/published"
)

func TestButtonSnapshotReplay(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	s, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	delete(s, "button_bindings_1040")
	s["sys_action"] = slices.DeleteFunc(s["sys_action"], func(a map[string]any) bool { return a["actiontype"] == "ui" })
	for _, c := range s["sys_column"] {
		if c["displaytype"] == "button" {
			c["action_id"] = nil
		}
		if fmt.Sprint(c["id"]) == "178921" {
			c["description"] = "现场文案"
			c["mask"] = "0000000000"
		}
	}
	// A removed field stays removed. Existing layout and field keys are stable.
	s["sys_column"] = slices.DeleteFunc(s["sys_column"], func(c map[string]any) bool { return fmt.Sprint(c["id"]) == "178924" })
	if err = published.Install(ctx, tx, s); err != nil {
		t.Fatal(err)
	}
	var valid bool
	err = tx.QueryRow(ctx, `select (select action_id=188012 and description='现场文案' and mask='0000000000' from xhsky_meta_runtime.sys_column where id=178921)
	and not exists(select from xhsky_meta_runtime.sys_action where scripts='ui.effect("report.copy")')
	and (select count(*)=12 from xhsky_meta_runtime.sys_action where actiontype='ui')`).Scan(&valid)
	if err != nil || !valid {
		t.Fatal("legacy replay", valid, err)
	}
	s["button_bindings_1040"] = []map[string]any{}
	if err = published.Install(ctx, tx, s); err != nil {
		t.Fatal(err)
	}
	err = tx.QueryRow(ctx, "select not exists(select from xhsky_meta_runtime.sys_action where actiontype='ui')").Scan(&valid)
	if err != nil || !valid {
		t.Fatal("explicitly cleared bindings restored", valid, err)
	}
}
