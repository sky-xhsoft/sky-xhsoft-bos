package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xh-sky/server/internal/store"
)

const migration1068 = "1068_portal_blocks.sql"

// what1068Installs are the conditions that hold after 1068 on a fresh and on
// an upgraded installation. Each entry is "<name>: <SQL boolean expression>".
var what1068Installs = []string{
	`work home portal: (select count(*)=1 from xhsky_meta_runtime.sys_portal where id=190752 and title='工作首页' and isactive='Y'
   and dataconf_id is null and listuiconf_id is null)`,
	`blocks: (select jsonb_agg(jsonb_build_object('key',block_key,'kind',kind,'order',order_no,'limit',row_limit,'width',default_width,
   'height',default_height,'active',isactive,'component',coalesce(component_key,''),'data',coalesce(dataconf_id::text,''))
   order by order_no)='[
   {"key":"inbox","kind":"component","order":10,"limit":10,"width":12,"height":"standard","active":"Y","component":"inbox","data":""},
   {"key":"favorites","kind":"component","order":20,"limit":100,"width":6,"height":"compact","active":"Y","component":"favorites","data":""},
   {"key":"exports","kind":"component","order":30,"limit":5,"width":6,"height":"compact","active":"Y","component":"exports","data":""},
   {"key":"notice","kind":"list","order":40,"limit":5,"width":6,"height":"standard","active":"Y","component":"","data":"190750"},
   {"key":"recent","kind":"component","order":50,"limit":1,"width":6,"height":"standard","active":"N","component":"recent","data":""}]'
   from xhsky_meta_runtime.sys_portal_block where portal_id=190752)`,
	`block sizes: (select bool_and(allowed_sizes='{"widths":[6,12],"heights":["compact","standard","tall"]}'::jsonb)
   from public.sys_portal_block where portal_id=190752)`,
	`sub-table tab: exists(select from xhsky_meta_runtime.sys_refbytable where id=190730 and sys_table_id=150021
   and sys_refby_table_id=190700 and sys_refby_column_id=190711 and displaymode='T' and isactive='Y')`,
	`block form: exists(select from xhsky_meta_runtime.sys_table where id=190700 and name='SYS_PORTAL_BLOCK'
   and sys_directory_id=190701 and isactive='Y' and mask='AMDQ')`,
	`block fields: (select count(*)=15 from xhsky_meta_runtime.sys_column where sys_table_id=190700 and isactive='Y')`,
	`kind options: exists(select from xhsky_meta_runtime.sys_column where id=190714 and sys_limitvalue_group_id=190702)`,
	`height options: exists(select from xhsky_meta_runtime.sys_column where id=190718 and sys_limitvalue_group_id=190703)`,
	`option values: (select count(*)=5 from xhsky_meta_runtime.sys_limitvalue where sys_limitvalue_group_id in (190702,190703) and isactive='Y')`,
	`block form permission: exists(select from public.b_groupperm where group_id=1 and sys_directory_id=190701)`,
	`portal list configuration optional in the form: (select count(*)=2 from public.sys_column where id in (151022,151023) and nullable='Y')`,
	`portal list configuration optional in the table: not exists(select from information_schema.columns
   where table_schema='public' and table_name='sys_portal' and column_name in ('dataconf_id','listuiconf_id') and is_nullable='NO')`,
	`announcement view form: exists(select from xhsky_meta_runtime.sys_table where id=190740 and lower(name)='sys_v_announcement' and mask='Q'
   and isactive='Y' and sys_directory_id=190741 and ismenuobj='N')`,
	`announcement view fields: (select count(*)=5 from xhsky_meta_runtime.sys_column where sys_table_id=190740 and isactive='Y')`,
	`announcement view permission: exists(select from public.b_groupperm p join public.b_groupperm o
   on o.group_id=p.group_id and o.sys_directory_id=187815 where p.sys_directory_id=190741 and p.permission<=1)`,
	`notice data configuration: exists(select from xhsky_meta_runtime.sys_listdataconf where id=190750 and sys_table_id=190740
   and orderbycolumn_id=190746 and columnmasks='8' and isactive='Y')`,
	`notice list style: exists(select from xhsky_meta_runtime.sys_listuiconf where id=190751 and isactive='Y')`,
	`work home parameter: exists(select from public.sys_param where id=190760 and name='portal.home_target'
   and value='page:portal?portalId=190752' and sys_client_id=1 and isactive='Y')`,
}

// X3 migration 1068: portal blocks, the work home portal and its parameter,
// on an empty installation and on an upgrade that holds personal home layouts
// of the superseded home page.
func TestPortalBlocksMigration(t *testing.T) {
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"fresh", "upgrade"} {
		t.Run(path, func(t *testing.T) {
			db := newMigrationDB(t, base, path+"68")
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
				if name > migration1068 || path == "upgrade" && name == migration1068 {
					continue
				}
				if err = os.Symlink(file, filepath.Join(stage, name)); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(filepath.Dir(stage))
			if err := store.Install(t.Context(), db); err != nil {
				t.Fatal(err)
			}
			if path == "upgrade" {
				// What an installed site holds before 1068: the portal table
				// requires its list configurations, and users saved home layouts
				// through /api/home/layout (plain keys and objects alike).
				if _, err = db.Exec(t.Context(), `insert into public.a_home_layout(actor_id,components) values
 (1,'["inbox", {"key":"notice"}, {"key":"favorites","height":"tall","width":"full"}, "recent"]')`); err != nil {
					t.Fatal(err)
				}
				var required bool
				if err = db.QueryRow(t.Context(), `select is_nullable='NO' from information_schema.columns
 where table_schema='public' and table_name='sys_portal' and column_name='dataconf_id'`).Scan(&required); err != nil || !required {
					t.Fatal("portal list configuration was not required before 1068", required, err)
				}
				if err = os.Symlink(filepath.Join(source, migration1068), filepath.Join(stage, migration1068)); err != nil {
					t.Fatal(err)
				}
				if err = store.Migrate(t.Context(), db); err != nil {
					t.Fatal(err)
				}
				var moved int
				err = db.QueryRow(t.Context(), `select (select components='[{"key":"inbox","width":12,"height":"standard","visible":true},
  {"key":"notice","width":6,"height":"standard","visible":true},
  {"key":"favorites","width":12,"height":"tall","visible":true}]' from public.sys_portal_layout where portal_id=190752 and user_id=1)::int
 + (select count(*)=1 from public.sys_portal_layout where portal_id=190752)::int`).Scan(&moved)
				if err != nil || moved != 2 {
					t.Fatal("home layouts were not moved to the work home portal", moved, err)
				}
			}
			// Running the migrator again neither fails nor repeats the migration.
			if err = store.Migrate(t.Context(), db); err != nil {
				t.Fatal(err)
			}
			for _, condition := range what1068Installs {
				name, sql, _ := strings.Cut(condition, ": ")
				var ok bool
				if err = db.QueryRow(t.Context(), "select "+sql).Scan(&ok); err != nil || !ok {
					t.Fatalf("%s: %v (%v)", name, ok, err)
				}
			}
			var recorded bool
			if err = db.QueryRow(t.Context(), `select exists(select from public.xhsky_migration where name=$1)`, migration1068).Scan(&recorded); err != nil || !recorded {
				t.Fatal("migration not recorded", recorded, err)
			}
		})
	}
}

// The view behind the announcement block holds exactly the published, started
// and unexpired announcements. It keeps sys_client_id, the column the row
// scope of every reader isolates on; the view itself is not tenant-aware.
func TestPortalBlocksAnnouncementView(t *testing.T) {
	db := installedTestPool(t)
	ctx := t.Context()
	if _, err := db.Exec(ctx, `insert into public.sys_announcement(sys_client_id,title,status,publish_at,expire_at)
values (1,'X3-live','published',now()-interval '1 hour',now()+interval '1 hour'),
 (1,'X3-soon','published',now()+interval '1 day',null),
 (1,'X3-expired','published',now()-interval '1 day',now()-interval '1 minute'),
 (1,'X3-draft','draft',null,null),
 (1,'X3-withdrawn','withdrawn',now()-interval '1 day',null),
 (1,'X3-open','published',null,null),
 (992,'X3-other-tenant','published',null,null)`); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(ctx, `select title from public.sys_v_announcement where sys_client_id=1 order by title`)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for rows.Next() {
		var title string
		if err = rows.Scan(&title); err != nil {
			t.Fatal(err)
		}
		titles = append(titles, title)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(titles) != 2 || titles[0] != "X3-live" || titles[1] != "X3-open" {
		t.Fatalf("visible announcements: %v", titles)
	}
}
