package app

import (
	"context"
	"fmt"
	"testing"
)

func TestChildObjectVersionAndParent(t *testing.T) {
	c := newAPITest(t)
	account := c.fixtureAccount("夹具客户甲")
	other := c.fixtureAccount("夹具客户乙")
	var row map[string]any
	c.json("POST", "/data/crm_quote?parent_table=crm_account&parent_id="+str(account), map[string]any{
		"valid_until": "2035-12-31T23:59:59Z",
	}, 201, &row)
	id := number(row["id"])
	t.Cleanup(func() { _, _ = c.db.Exec(context.Background(), "delete from crm_quote where id=$1", id) })
	path := fmt.Sprintf("/data/crm_quote/%d?parent_table=crm_account&parent_id=%d", id, account)
	c.json("GET", fmt.Sprintf("/data/crm_quote/%d?parent_table=crm_account&parent_id=%d", id, other), nil, 404, nil)
	c.json("GET", path, nil, 200, &row)
	// The published form hides the approval version in the object layout.
	currentVersion := func() int64 { return c.fixtureID("select version from crm_quote where id=$1", id) }
	version := currentVersion()
	c.json("PATCH", path, map[string]any{"_version": version, "discount_pct": 7}, 200, nil)
	c.json("PATCH", path, map[string]any{"_version": version, "discount_pct": 9}, 409, nil)
	c.json("PATCH", path, map[string]any{"_version": version + 1, "account_id": other}, 422, nil)
	c.json("PATCH", path, map[string]any{"_version": 0, "discount_pct": 2}, 422, nil)
	c.json("PATCH", path, map[string]any{"_version": 1.5, "discount_pct": 3}, 422, nil)
	c.json("GET", path, nil, 200, &row)
	if c.fixtureID("select discount_pct::bigint from crm_quote where id=$1", id) != 7 || currentVersion() != version+1 || number(row["account_id"]) != account {
		t.Fatal(row)
	}
	// Existing integrations without a revision remain supported, but still advance it.
	c.json("PATCH", path, map[string]any{"discount_pct": 4}, 200, nil)
	c.json("GET", path, nil, 200, &row)
	if c.fixtureID("select discount_pct::bigint from crm_quote where id=$1", id) != 4 || currentVersion() != version+2 {
		t.Fatal(row)
	}
}
