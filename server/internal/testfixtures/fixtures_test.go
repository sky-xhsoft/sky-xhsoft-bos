package testfixtures

import (
	"context"
	"testing"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/testutil"
)

func TestExplicitInstallationAndIsolation(t *testing.T) {
	ctx := context.Background()
	db := testutil.InstalledDB(t)
	r := meta.NewRegistryStore()
	if err := r.Load(ctx, db); err != nil {
		t.Fatal(err)
	}
	if r.Current().HasTable(Document) || r.Current().TableName(DocumentID) != "" {
		t.Fatal("fixture was implicitly installed in the template")
	}
	if err := Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := r.Load(ctx, db); err != nil {
		t.Fatal(err)
	}
	first := r.Current()
	if err := Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := r.Load(ctx, db); err != nil {
		t.Fatal(err)
	}
	installed := r.Current()
	if installed.Version() != first.Version() || installed.TableName(DocumentID) != Document {
		t.Fatal("installation must be explicit and idempotent")
	}
	if installed.Storage("q4_test_tree_east") != "q4_test_tree_node" ||
		!installed.HasColumn("q4_test_tree_node", "private_note") || installed.HasColumn("q4_test_tree_east", "private_note") {
		t.Fatal("logical fixture lost its hidden real field boundary")
	}
	if !installed.HasColumn(Document, "version") || !installed.HasColumn(Document, "execution_id") {
		t.Fatal("document fixture lost its concurrency contract")
	}
}

func TestFixtureDatabaseNames(t *testing.T) {
	for _, name := range []string{"xhsky_dev", "xhsky_dev_cxc", "postgres", "xhsky_e2e_cxc;drop", "sky_bos"} {
		if databaseName.MatchString(name) {
			t.Fatalf("unsafe fixture database: %s", name)
		}
	}
	for _, name := range []string{"xhsky_test_cxc", "xhsky_e2e_cxc"} {
		if !databaseName.MatchString(name) {
			t.Fatalf("isolated database rejected: %s", name)
		}
	}
}
