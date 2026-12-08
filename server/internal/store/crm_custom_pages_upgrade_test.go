package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"xh-sky/server/internal/store"
)

// H12 migration 1063: the generic dashboard and kanban configuration is
// removed and sys_page accepts the CRM custom pages, on an empty installation
// and on an upgrade of a database that used the removed pages.
func TestCRMCustomPagesMigration(t *testing.T) {
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"fresh", "upgrade"} {
		t.Run(path, func(t *testing.T) {
			db := newMigrationDB(t, base, path+"63")
			stage := filepath.Join(t.TempDir(), "migrations")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob(filepath.Join(source, "*.sql"))
			if err != nil {
				t.Fatal(err)
			}
			const migration = "1063_crm_custom_pages.sql"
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
				// What an installed site can hold: a package directory and a
				// subsystem home on the removed pages, a site page using a
				// removed component and package ledger rows of the removed kinds.
				for _, sql := range []string{
					`insert into public.sys_page(id,page_key,component_key) values(1063002,'site:board','page:board')`,
					`insert into public.sys_directory(id,name,description,sys_tablecategory_id,isactive,nav_page_id,nav_props,nav_home)
 select 1063003,'H12 首页','H12 首页',sys_tablecategory_id,'Y',189790,'{"portalId":"1063001"}',true from public.sys_table where id=10010`,
					`update public.sys_subsystem set nav_page_id=1063002,nav_props='{"table":"sys_table","layout":"x"}' where id=(select min(id) from public.sys_subsystem)`,
					`insert into public.xhsky_package_item values
 (0,'h12','dir.home','directory',1063003,'{"name":"H12 首页","isactive":"Y","nav_page_id":"189790"}'),
 (0,'h12','page.dashboard','base-page',189790,'{"page_key":"page:dashboard"}'),
 (0,'h12','widget.rate','dashboard-widget',1,'{}'),
 (0,'h12','scope.mine','dashboard-scope',2,'{}'),
 (0,'h12','layout.board','view-layout',3,'{}')`,
				} {
					if _, err = db.Exec(t.Context(), sql); err != nil {
						t.Fatal(sql, err)
					}
				}
				if err = os.Symlink(filepath.Join(source, migration), filepath.Join(stage, migration)); err != nil {
					t.Fatal(err)
				}
				if err = store.Migrate(t.Context(), db); err != nil {
					t.Fatal(err)
				}
				var ok bool
				err = db.QueryRow(t.Context(), `select exists(select from public.sys_directory where id=1063003 and isactive='N')
 and exists(select from xhsky_package_item where stable_key='dir.home' and applied->>'isactive'='N' and applied->>'nav_page_id'='189790')
 and not exists(select from xhsky_package_item where package_key='h12' and stable_key<>'dir.home')
 and not exists(select from public.sys_subsystem where nav_page_id is not null or nav_props is not null)
 and not exists(select from public.sys_page where id=1063002)`).Scan(&ok)
				if err != nil || !ok {
					t.Fatal("upgrade cleanup", ok, err)
				}
			}
			var ok bool
			err = db.QueryRow(t.Context(), `select to_regclass('public.sys_dashboard_widget') is null and to_regclass('public.sys_dashboard_scope') is null
 and to_regclass('public.sys_view_layout') is null and to_regclass('xhsky_meta_runtime.sys_dashboard_widget') is null
 and to_regclass('xhsky_meta_runtime.sys_dashboard_scope') is null and to_regclass('xhsky_meta_runtime.sys_view_layout') is null
 and not exists(select from information_schema.columns where table_name='sys_portal' and column_name='dashboard_periods')
 and not exists(select from public.sys_table where id in (189700,189750,189800))
 and not exists(select from xhsky_meta_runtime.sys_table where id in (189700,189750,189800))
 and not exists(select from public.sys_column where id between 189701 and 189761 or id=189775 or id between 189801 and 189822)
 and not exists(select from xhsky_meta_runtime.sys_column where id between 189701 and 189761 or id=189775 or id between 189801 and 189822)
 and not exists(select from public.sys_directory where id in (189770,189771,189826))
 and not exists(select from xhsky_meta_runtime.sys_directory where id in (189770,189771,189826))
 and not exists(select from public.b_groupperm where sys_directory_id in (189770,189771,189826))
 and not exists(select from public.sys_page where component_key in ('page:dashboard','page:board'))
 and (select array_agg(page_key order by page_key) from public.sys_page)='{page:managed,page:portal,page:system-commands}'
 and not exists(select from xhsky_form_upgrade_property where relation_name='sys_page' and record_id in (189790,189830)
     or relation_name='sys_table' and record_id in (189700,189750,189800)
     or relation_name='sys_directory' and record_id in (189770,189771,189826)
     or relation_name='sys_column' and (record_id between 189701 and 189761 or record_id=189775 or record_id between 189801 and 189822))
 and exists(select from public.sys_param where name='business.timezone' and value_required='Y')
 and exists(select from information_schema.columns where table_schema='xhsky_state' and table_name='edge' and column_name='after_action_id')
 and exists(select from xhsky_migration where name=$1)`, migration).Scan(&ok)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
			tx, err := db.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(t.Context())
			if _, err = tx.Exec(t.Context(), "insert into sys_page(page_key,component_key) values('t:home','crm:home'),('t:board','crm:board'),('t:portal','page:portal'),('t:managed','page:managed')"); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"page:dashboard", "page:board"} {
				if _, err = tx.Exec(t.Context(), "savepoint s"); err != nil {
					t.Fatal(err)
				}
				if _, err = tx.Exec(t.Context(), "insert into sys_page(page_key,component_key) values('t:x',$1)", key); err == nil {
					t.Fatal("removed component accepted", key)
				}
				if _, err = tx.Exec(t.Context(), "rollback to savepoint s"); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
