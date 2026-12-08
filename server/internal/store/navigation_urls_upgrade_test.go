package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"xh-sky/server/internal/store"
)

// I1 migration 1064: navigation targets are written in url and the page
// registry with the merged nav_* fields is removed, on an empty installation
// and on an upgrade of a database holding every former target kind.
func TestNavigationURLMigration(t *testing.T) {
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"fresh", "upgrade"} {
		t.Run(path, func(t *testing.T) {
			db := newMigrationDB(t, base, path+"64")
			stage := filepath.Join(t.TempDir(), "migrations")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob(filepath.Join(source, "*.sql"))
			if err != nil {
				t.Fatal(err)
			}
			const migration = "1064_navigation_urls.sql"
			for _, file := range files {
				name := filepath.Base(file)
				// Keep independent action migrations current for the publishing binary.
				if path == "upgrade" && name == migration {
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
				// What an installed site can hold (5180: the CRM workspace
				// menu, its subsystem home and the CRM report menus).
				for _, sql := range []string{
					`insert into public.sys_page(id,page_key,component_key,props_schema) values(1064001,'site:opportunities','crm:board','{}')`,
					`insert into public.sys_directory(id,name,description,sys_tablecategory_id,isactive,nav_page_id,nav_props,nav_home)
 select 1064002,'I1 看板','I1 看板',sys_tablecategory_id,'Y',1064001,'{"table":"sys_table"}',true from public.sys_table where id=10010`,
					`insert into public.sys_directory(id,name,sys_tablecategory_id,isactive,nav_report_id)
 select 1064003,'I1 报表',sys_tablecategory_id,'N',5 from public.sys_table where id=10010`,
					`insert into public.sys_directory(id,name,sys_tablecategory_id,isactive,nav_report_id,nav_bound_template)
 select 1064004,'I1 报表 2',sys_tablecategory_id,'N',6,false from public.sys_table where id=10010`,
					`insert into public.sys_directory(id,name,sys_tablecategory_id,isactive,nav_portal_id)
 select 1064005,'I1 门户',sys_tablecategory_id,'N',7 from public.sys_table where id=10010`,
					`insert into public.sys_directory(id,name,sys_tablecategory_id,isactive,nav_view_table_id,nav_layout_id)
 select 1064006,'I1 视图',sys_tablecategory_id,'N',10010,8 from public.sys_table where id=10010`,
					`insert into public.sys_directory(id,name,sys_tablecategory_id,isactive,url)
 select 1064007,'I1 旧页面',sys_tablecategory_id,'N','page:portal' from public.sys_table where id=10010`,
					`update public.sys_subsystem set nav_page_id=1064001,nav_props='{"table":"sys_table","title":"A B&C"}' where id=(select min(id) from public.sys_subsystem)`,
					`insert into public.xhsky_package_item values
 (0,'i1','dir.board','directory',1064002,'{"name":"I1 看板","nav_page_id":"1064001","nav_props":"{\"table\":\"sys_table\"}"}'),
 (0,'i1','page.board','page',1064001,'{"page_key":"crm:board"}')`,
					`insert into public.sys_package_manifest(sys_client_id,package_key,version,manifest) values(0,'i1',1,'{"key":"i1","version":1,"items":[
 {"key":"sub","type":"base-subsystem","phase":"define","values":{"name":"系统管理"},"conflict":"preserve","source_version":1},
 {"key":"cat","type":"category","phase":"define","refs":{"sys_subsystem_id":"sub"},"values":{"name":"I1","isactive":"Y"},"conflict":"preserve","source_version":1},
 {"key":"page.board","type":"page","phase":"define","values":{"page_key":"site:opportunities","component_key":"crm:board","props_schema":"{}","isactive":"Y"},"conflict":"preserve","source_version":1},
 {"key":"dir.board","type":"directory","phase":"define","refs":{"nav_page_id":"page.board","sys_tablecategory_id":"cat"},"values":{"name":"I1 看板","isactive":"Y","nav_props":"{\"table\":\"sys_table\"}"},"conflict":"preserve","source_version":1}]}')`,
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
				err = db.QueryRow(t.Context(), `select
     (select url='crm:board?table=sys_table' and nav_home from public.sys_directory where id=1064002)
 and (select url='report:5?template=1' from public.sys_directory where id=1064003)
 and (select url='report:6' from public.sys_directory where id=1064004)
 and (select url='portal:7' from public.sys_directory where id=1064005)
 and (select url='table:sys_table?layout=8' from public.sys_directory where id=1064006 and exists(select from public.sys_table where id=10010 and lower(name)='sys_table'))
 and (select url='table:sys_portal' from public.sys_directory where id=1064007)
 and (select url='crm:board?table=sys_table&title=A%20B%26C' from public.sys_subsystem where id=(select min(id) from public.sys_subsystem))
 and (select applied->>'url'='crm:board?table=sys_table' and not applied ? 'nav_page_id' and not applied ? 'nav_props'
      from xhsky_package_item where package_key='i1' and stable_key='dir.board')
 and not exists(select from xhsky_package_item where package_key='i1' and kind='page')
 and (select jsonb_array_length(manifest->'items')=3
      and manifest->'items'->2='{"key":"dir.board","type":"directory","phase":"define","refs":{"sys_tablecategory_id":"cat"},"values":{"url":"crm:board?table=sys_table","name":"I1 看板","isactive":"Y"},"conflict":"preserve","source_version":1}'::jsonb
      from public.sys_package_manifest where package_key='i1')`).Scan(&ok)
				if err != nil || !ok {
					t.Fatal("upgrade conversion", ok, err)
				}
			}
			var ok bool
			err = db.QueryRow(t.Context(), `select to_regclass('public.sys_page') is null and to_regclass('xhsky_meta_runtime.sys_page') is null
 and not exists(select from information_schema.columns where table_schema in ('public','xhsky_meta_runtime')
     and table_name in ('sys_directory','sys_subsystem') and column_name in
     ('nav_page_id','nav_props','nav_report_id','nav_portal_id','nav_layout_id','nav_view_table_id','nav_bound_template'))
 and exists(select from information_schema.columns where table_schema='public' and table_name='sys_directory' and column_name='nav_home')
 and exists(select from public.sys_column where id in (189126,189900))
 and not exists(select from public.sys_table where id=189100)
 and not exists(select from public.sys_column where sys_table_id=189100 or id between 187928 and 187935 or id between 189120 and 189125)
 and not exists(select from xhsky_meta_runtime.sys_column where sys_table_id=189100 or id between 187928 and 187935 or id between 189120 and 189125)
 and not exists(select from public.sys_directory where id=189114)
 and not exists(select from public.b_groupperm where sys_directory_id=189114)
 and not exists(select from xhsky_form_upgrade_property where relation_name='sys_page'
     or relation_name='sys_table' and record_id=189100 or relation_name='sys_directory' and record_id=189114
     or relation_name='sys_column' and (record_id between 187928 and 187935 or record_id between 189120 and 189125))
 and exists(select from public.sys_table where url='page:system-commands' and isactive='Y')
 and (select count(*)=2 from public.sys_directory where id in (188101,188102) and url in ('table:mu_favorite','table:u_favorite'))
 and exists(select from xhsky_migration where name=$1)`, migration).Scan(&ok)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
		})
	}
}
