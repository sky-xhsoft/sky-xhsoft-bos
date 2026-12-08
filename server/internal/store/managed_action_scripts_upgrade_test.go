package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/store"
)

// I2: migration 1065 writes managed action steps as equivalent scripts and
// removes the step tables, both on a new database and on an installed one.
const managedScriptMigration = "1065_managed_action_scripts.sql"

const managedStepsSQL = `
insert into public.sys_action(id,name,description,sys_table_id,displaytype,actiontype,isactive,managed_options)
values(9906500,'I2_STEPS','I2',15310,'objbutton','managed','Y','{"navigate":"made","parameters":[{"key":"p","label":"P"}]}');
insert into public.sys_action_step(id,action_id,seq,operation,target_table,target_relation,condition,result_alias,batch) values
 (9906501,9906500,1,'update','sys_action','self','{"source":"field.comments","equals":""}','stamp',null),
 (9906502,9906500,2,'create','sys_action','',null,'made',null),
 (9906503,9906500,3,'batch_update','sys_column','self',null,'off','{"field":"action_id","limit":5,"where":[{"field":"name","op":"eq","value":"a"},{"field":"comments","op":"null"}]}'),
 (9906504,9906500,4,'query','sys_action','',null,'found',null),
 (9906505,9906500,5,'select','sys_action','result.found',null,'sel',null);
insert into public.sys_action_mapping(id,step_id,target_field,source_kind,source_value,controlled) values
 (9906511,9906501,'comments','field','name',true),
 (9906512,9906502,'name','constant','X',false),
 (9906513,9906502,'description','input','p',false),
 (9906514,9906502,'comments','result','stamp.description',false),
 (9906515,9906503,'isactive','constant','N',false),
 (9906516,9906504,'name','result','made.name',false);
do $$ begin
    insert into xhsky_meta_runtime.sys_action select * from public.sys_action where id=9906500;
    if to_regclass('xhsky_meta_runtime.sys_action_step') is not null then
        insert into xhsky_meta_runtime.sys_action_step select * from public.sys_action_step where action_id=9906500;
        insert into xhsky_meta_runtime.sys_action_mapping select m.* from public.sys_action_mapping m
            join public.sys_action_step s on s.id=m.step_id where s.action_id=9906500;
    end if;
end $$;`

const managedStepsScript = `// 迁移 1065 由原执行步骤转写：顺序、条件、字段映射、结果别名与批量范围不变。
const result = (r) => r === null ? api.fail("引用的前步结果未生成") : r;
let r_stamp = null, r_made = null, r_off = null, r_found = null, r_sel = null;
// 步骤 1：update sys_action
if (api.text(api.get(api.record, "comments")) === "") {
  const values = {"comments": api.get(api.record, "name")};
  r_stamp = api.update(api.select("sys_action", api.record.id), values, {controlled: ["comments"]});
}
// 步骤 2：create sys_action
{
  const values = {"name": "X", "description": api.param("p"), "comments": api.get(result(r_stamp), "description")};
  r_made = api.create("sys_action", values);
}
// 步骤 3：batch_update sys_column
{
  const values = {"isactive": "N"};
  for (const row of api.query("sys_column", [["action_id", "eq", api.record.id], ["name", "eq", "a"], ["comments", "eq", null]], {limit: 5})) api.update(row, values);
}
// 步骤 4：query sys_action
{
  const values = {"name": api.get(result(r_made), "name")};
  r_found = api.find("sys_action", values);
}
// 步骤 5：select sys_action
{
  r_sel = api.select("sys_action", api.get(result(r_found), "id"));
}
if (api.ids.length === 1) {
  if (r_made === null) api.fail("导航结果步骤未执行");
  return {open: r_made};
}
`

func TestManagedActionScriptMigration(t *testing.T) {
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	if err := managedaction.CompileScript(managedStepsScript); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"fresh", "upgrade"} {
		t.Run(path, func(t *testing.T) {
			ctx := t.Context()
			db := newMigrationDB(t, base, path+"65")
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
				if name > managedScriptMigration || path == "upgrade" && name == managedScriptMigration {
					continue
				}
				if err = os.Symlink(file, filepath.Join(stage, name)); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(filepath.Dir(stage))
			if err = store.Install(ctx, db); err != nil {
				t.Fatal(err)
			}
			if path == "upgrade" {
				if _, err = db.Exec(ctx, managedStepsSQL); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(filepath.Join(source, managedScriptMigration), filepath.Join(stage, managedScriptMigration)); err != nil {
					t.Fatal(err)
				}
				if err = store.Migrate(ctx, db); err != nil {
					t.Fatal(err)
				}
				for _, schema := range []string{"public", "xhsky_meta_runtime"} {
					var script, options string
					if err = db.QueryRow(ctx, "select scripts, managed_options::text from "+schema+".sys_action where id=9906500").Scan(&script, &options); err != nil {
						t.Fatal(schema, err)
					}
					if script != managedStepsScript || options != `{"parameters": [{"key": "p", "label": "P"}]}` {
						t.Fatalf("%s:\n%s\n%s", schema, script, options)
					}
				}
			}
			// A publication made before 1065 converts the same way.
			var compat, rest string
			if err = db.QueryRow(ctx, `select s->'sys_action'->0->>'scripts', (s - 'sys_action')::text from public.xhsky_managed_script_compat(jsonb_build_object(
 'sys_action', jsonb_build_array(jsonb_build_object('id',9906500,'actiontype','managed','managed_options','{"navigate":"made","parameters":[{"key":"p","label":"P"}]}'::jsonb)),
 'sys_action_step', jsonb_build_array(
   jsonb_build_object('id',2,'action_id',9906500,'seq',2,'operation','create','target_table','sys_action','target_relation','','condition',null,'result_alias','made','batch',null),
   jsonb_build_object('id',1,'action_id',9906500,'seq',1,'operation','update','target_table','sys_action','target_relation','self','condition','{"source":"field.comments","equals":""}'::jsonb,'result_alias','stamp','batch',null),
   jsonb_build_object('id',3,'action_id',9906500,'seq',3,'operation','batch_update','target_table','sys_column','target_relation','self','condition',null,'result_alias','off','batch','{"field":"action_id","limit":5,"where":[{"field":"name","op":"eq","value":"a"},{"field":"comments","op":"null"}]}'::jsonb),
   jsonb_build_object('id',4,'action_id',9906500,'seq',4,'operation','query','target_table','sys_action','target_relation','','condition',null,'result_alias','found','batch',null),
   jsonb_build_object('id',5,'action_id',9906500,'seq',5,'operation','select','target_table','sys_action','target_relation','result.found','condition',null,'result_alias','sel','batch',null)),
 'sys_action_mapping', jsonb_build_array(
   jsonb_build_object('id',11,'step_id',1,'target_field','comments','source_kind','field','source_value','name','controlled',true),
   jsonb_build_object('id',13,'step_id',2,'target_field','description','source_kind','input','source_value','p','controlled',false),
   jsonb_build_object('id',12,'step_id',2,'target_field','name','source_kind','constant','source_value','X','controlled',false),
   jsonb_build_object('id',14,'step_id',2,'target_field','comments','source_kind','result','source_value','stamp.description','controlled',false),
   jsonb_build_object('id',15,'step_id',3,'target_field','isactive','source_kind','constant','source_value','N','controlled',false),
   jsonb_build_object('id',16,'step_id',4,'target_field','name','source_kind','result','source_value','made.name','controlled',false)),
 'sys_table', '[]'::jsonb)) s`).Scan(&compat, &rest); err != nil {
				t.Fatal(err)
			}
			if compat != managedStepsScript || rest != `{"sys_table": []}` {
				t.Fatalf("compat:\n%s\n%s", compat, rest)
			}
			var ok bool
			err = db.QueryRow(ctx, `select to_regclass('public.sys_action_step') is null and to_regclass('public.sys_action_mapping') is null
 and to_regclass('xhsky_meta_runtime.sys_action_step') is null and to_regclass('xhsky_meta_runtime.sys_action_mapping') is null
 and exists(select from public.sys_column where id=190400 and sys_table_id=15310 and dbname='MANAGED_OPTIONS' and displaytype='json')
 and exists(select from xhsky_form_upgrade_property where relation_name='sys_column' and record_id=190400)
 and not exists(select from public.sys_form_ui_binding where component_key='managed-action-steps')
 and not exists(select from xhsky_meta_runtime.sys_form_ui_binding where component_key='managed-action-steps')
 and not exists(select from public.sys_action where managed_options ? 'navigate')
 and exists(select from xhsky_migration where name=$1)`, managedScriptMigration).Scan(&ok)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
		})
	}
}
