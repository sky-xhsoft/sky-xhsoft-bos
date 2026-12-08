package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"xh-sky/server/internal/store"
)

// H8: personal-option groups, units, hints, display types, legacy aliases and the
// notification empty-state texts, on a fresh install and on an upgrade.
func TestOptionGroupsMigration(t *testing.T) {
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	const migration = "1056_option_groups_notification_empty.sql"
	for _, path := range []string{"fresh", "upgrade"} {
		t.Run(path, func(t *testing.T) {
			db := newMigrationDB(t, base, path+"56")
			stage := filepath.Join(t.TempDir(), "migrations")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob(filepath.Join(source, "*.sql"))
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				name := filepath.Base(file)
				if name > migration || path == "upgrade" && name == migration {
					continue
				}
				if err = os.Symlink(file, filepath.Join(stage, name)); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(filepath.Dir(stage))
			if err = store.Install(t.Context(), db); err != nil {
				t.Fatal(err)
			}
			if path == "upgrade" {
				// A renamed factory option and a site-changed order keep their values.
				if _, err = db.Exec(t.Context(), `update public.sys_option set orderno=98 where id=120207;
 update public.sys_option set name='SITE_SEARCH' where id=120203`); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(filepath.Join(source, migration), filepath.Join(stage, migration)); err != nil {
					t.Fatal(err)
				}
				if err = store.Migrate(t.Context(), db); err != nil {
					t.Fatal(err)
				}
				for _, check := range []string{
					`select orderno=98 and unit='秒' from xhsky_meta_runtime.sys_option where id=120207`,
					`select group_key is null and displaytype is null from xhsky_meta_runtime.sys_option where id=120203`,
				} {
					var ok bool
					if err = db.QueryRow(t.Context(), check).Scan(&ok); err != nil || !ok {
						t.Fatal(check, ok, err)
					}
				}
			} else {
				var ok bool
				if err = db.QueryRow(t.Context(), `select orderno=65 and group_key='message' from xhsky_meta_runtime.sys_option where id=120207`).Scan(&ok); err != nil || !ok {
					t.Fatal(ok, err)
				}
			}
			var ok bool
			err = db.QueryRow(t.Context(), `select
 (select string_agg(group_key,',' order by order_no)='ui,alert,message,business,other' from xhsky_meta_runtime.sys_option_group) and
 (select count(*)=5 from xhsky_meta_runtime.sys_column where id between 189510 and 189514 and sys_table_id=14423) and
 (select count(*)=6 from xhsky_meta_runtime.sys_column where sys_table_id=189500) and
 exists(select from xhsky_meta_runtime.sys_table where id=189500 and pk_column_id=189502 and sys_directory_id=189501) and
 (select string_agg(value||'='||description,',' order by orderno)='off=关闭,sound1=声音1,sound2=声音2,sound3=声音3,sound4=声音4,sound5=声音5,sound6=声音6,sound7=声音7'
    from xhsky_meta_runtime.sys_limitvalue where sys_limitvalue_group_id=189520) and
 (select displaytype='sound' and sys_limitvalue_group_id=189520 and hint<>'' from xhsky_meta_runtime.sys_option where id=120202) and
 (select legacy_name='portal185' and displaytype='check' and sys_limitvalue_group_id=238 and group_key='business'
    from xhsky_meta_runtime.sys_option where id=120208) and
 (select unit='分钟' from xhsky_meta_runtime.sys_option where id=120206) and
 (select string_agg(source_key||'='||empty_text,',' order by source_key)='approval=没有待您审批的单据,job=暂无后台任务消息,workflow=暂无工作流通知'
    from xhsky_meta_runtime.sys_notification_source) and
 (select count(*)=3 from public.xhsky_form_upgrade_property where relation_name='sys_notification_source' and property='empty_text') and
 exists(select from xhsky_migration where name=$1)`, migration).Scan(&ok)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
		})
	}
}
