package app

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestMembershipChoicesAndAdminRevocationAreLive(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	stamp := fmt.Sprint(time.Now().UnixNano() % 100000000)
	group := c.create("sys_groups", map[string]any{"name": "CX8_choices_" + stamp})
	user := c.create("sys_users", map[string]any{"name": "cx8_choices_" + stamp, "truename": "即时成员", "email": "cx6@example.test"})
	var refs []Ref
	c.json("GET", "/references/10057?ak=CX8_choices_"+stamp, nil, 200, &refs)
	if len(refs) != 1 || str(refs[0].ID) != group {
		t.Fatal("ordinary reference missed a live group", refs)
	}
	check := func(path, id string) {
		t.Helper()
		refs = nil
		c.json("GET", path, nil, 200, &refs)
		for _, ref := range refs {
			if str(ref.ID) == id {
				return
			}
		}
		t.Fatalf("live membership candidate %s missing: %+v", id, refs)
	}
	check("/b/sys_users/1/membership-choices", group)
	check("/b/sys_groups/"+group+"/membership-choices", user)
	c.json("GET", "/b/sys_groups/999999999/membership-choices", nil, 403, nil)
	c.json("GET", "/b/sys_table/10010/membership-choices", nil, 404, nil)
	t.Cleanup(func() {
		execSQL(t, c, "insert into b_security_admin(user_id) values(1) on conflict do nothing")
		publishMetadata(t, c)
	})
	if _, err := c.db.Exec(ctx, "delete from b_security_admin where user_id=1"); err != nil {
		t.Fatal(err)
	}
	// Management capability is revoked immediately, without publishing structure.
	c.json("GET", "/b/sys_users/1/membership-choices", nil, 403, nil)
}
