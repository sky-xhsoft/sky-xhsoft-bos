package store_test

import (
	"context"
	"testing"

	"xh-sky/server/internal/managedaction"
)

// I3 migration 1066: ui actions carry their effect as a JS script.
const uiScriptsMigration = "../../migrations/1066_ui_action_scripts.sql"

func TestUIActionScriptsInstall(t *testing.T) {
	tx := renameTestTx(t)
	renameCheck(t, tx, `select not exists(select from information_schema.columns where table_name='sys_action' and column_name='ui_effect')
 and not exists(select from public.sys_column where id=188018)
 and not exists(select from public.xhsky_form_upgrade_property where relation_name='sys_action' and property='ui_effect')
 and not exists(select from public.xhsky_form_upgrade where relation_name='sys_column' and record_id=188018)`)
	rows, err := tx.Query(context.Background(), `select a.id,lower(t.name),coalesce(a.scripts,'') from public.sys_action a
 join public.sys_table t on t.id=a.sys_table_id where a.id between 188003 and 188015 or a.id between 189400 and 189408`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id int64
		var table, script string
		if err = rows.Scan(&id, &table, &script); err != nil {
			t.Fatal(err)
		}
		// Every converted action opens one effect registered for its host form.
		if key, _, ok := managedaction.ScriptUIEffect(script, table); !ok || key == "" {
			t.Errorf("action %d on %s: script %q (%s)", id, table, script, key)
		}
		count++
	}
	if err = rows.Err(); err != nil || count != 22 {
		t.Fatal("ui actions", count, err)
	}
}

func TestUIActionScriptsInstalledUpgrade(t *testing.T) {
	tx := renameTestTx(t)
	// Restore a 1065 installation: the effect key column and field, the key's
	// baselines (one customized), the runtime copy and a site-defined ui action.
	renameExec(t, tx, `create temp table i3_expected on commit drop as
   select id,scripts from public.sys_action where actiontype='ui' or id=160048;
 alter table public.sys_action add column ui_effect text;
 update public.sys_action set ui_effect=substring(scripts from '^ui\.effect\("([^"]+)"\)$'),scripts=null
   where actiontype='ui' and scripts ~ '^ui\.effect\("[^"]+"\)$';
 update public.sys_action set ui_effect='certificate.view' where id=160048;
 update public.xhsky_form_upgrade_property set property='ui_effect',
   applied_value=to_jsonb(substring(applied_value#>>'{}' from '^ui\.effect\("([^"]+)"\)$')),
   product_value=to_jsonb(substring(product_value#>>'{}' from '^ui\.effect\("([^"]+)"\)$'))
   where relation_name='sys_action' and property='scripts' and product_value#>>'{}' ~ '^ui\.effect\(';
 update public.xhsky_form_upgrade_property set applied_value='"identity.permissions"',customized=true
   where relation_name='sys_action' and record_id=188003 and property='ui_effect';
 insert into public.sys_action(id,sys_table_id,name,description,displaytype,actiontype,ui_effect,scripts,saveobj,isactive)
   select 9866001,id,'site_ui','现场界面','objbutton','ui','identity.password','never run','none','Y'
   from public.sys_table where lower(name)='sys_users';
 select public.xhsky_upgrade_system_form('1040_button_actions.sql','sys_column',188018,null,
   '{"sys_table_id":15310,"name":"SYS_ACTION.UI_EFFECT","dbname":"UI_EFFECT","description":"受管界面效果","orderno":345,"mask":"1111001000","coltype":"VARCHAR2(80)","nullable":"Y","modifiable":"Y","isactive":"Y","displaytype":"text","obtainmanner":"byPage"}',
   '{"table_name":"SYS_ACTION"}');
 alter table xhsky_meta_runtime.sys_action add column ui_effect text;
 update xhsky_meta_runtime.sys_action r set ui_effect=p.ui_effect,scripts=p.scripts from public.sys_action p
   where p.id=r.id and p.ui_effect is not null;`)
	renameCheck(t, tx, `select (select count(*)=22 from public.sys_action where actiontype='ui' and ui_effect is not null and id<9000000)
 and exists(select from public.sys_column where id=188018)`)
	renameSQLFile(t, tx, uiScriptsMigration)
	renameCheck(t, tx, `select
 (select bool_and(a.scripts is not distinct from e.scripts) and count(*)=(select count(*) from i3_expected)
   from i3_expected e join public.sys_action a on a.id=e.id)
 and (select scripts='ui.effect("identity.password")' from public.sys_action where id=9866001)
 and (select bool_and(r.scripts is not distinct from e.scripts) from i3_expected e join xhsky_meta_runtime.sys_action r on r.id=e.id)
 and not exists(select from information_schema.columns where table_name='sys_action' and column_name='ui_effect')
 and not exists(select from public.sys_column where id=188018)
 and not exists(select from public.xhsky_form_upgrade where relation_name='sys_column' and record_id=188018)
 and not exists(select from public.xhsky_form_upgrade_property where relation_name='sys_column' and record_id=188018)
 and not exists(select from public.xhsky_form_upgrade_property where relation_name='sys_action' and property='ui_effect')
 and (select customized and applied_value='"ui.effect(\"identity.permissions\")"'::jsonb
   and product_value='"ui.effect(\"identity.password\")"'::jsonb
   from public.xhsky_form_upgrade_property where relation_name='sys_action' and record_id=188003 and property='scripts')
 and (select count(*)=21 from public.xhsky_form_upgrade_property p where relation_name='sys_action' and property='scripts'
   and not customized and record_id in (select id from i3_expected) and product_value=(select to_jsonb(scripts) from public.sys_action where id=p.record_id))`)
}
