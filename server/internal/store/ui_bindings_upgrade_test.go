package store_test

import "testing"

func TestFormUIBindingsLegacyUpgrade(t *testing.T) {
	tx := renameTestTx(t)
	// 1037 predates 1064, which merged the navigation fields into url.
	renameExec(t, tx, `alter table public.sys_directory add column nav_portal_id bigint,add column nav_report_id bigint,
 add column nav_view_table_id bigint,add column nav_layout_id bigint;
 drop function public.xhsky_ui_compat(jsonb);
 drop table public.sys_form_ui_binding,public.sys_command_binding;
 delete from public.xhsky_form_upgrade_property where relation_name in ('sys_form_ui_binding','sys_command_binding');
 update sys_table set url='page:portal' where id=150004;
 update sys_directory set description='现场帮助',isactive='N' where id=1600;
 insert into sys_directory(id,name,description,sys_tablecategory_id,isactive,url)
 values(1980712,'legacy_portal','门户',100,'Y','page:portal');
 insert into sys_dw_tools(id,name,sys_dw_link,sys_dw_img,isactive) values(1980713,'现场工具','/downloads/site.zip','/assets/custom.svg','Y');
 insert into a_config_revision(kind,object_id,revision) values('f502',1980713,17);
 insert into xhsky_default_view(user_id,table_name,view_id) values(1,'sys_dw_tools',-1980713)
 on conflict(user_id,table_name) do update set view_id=excluded.view_id;`)
	renameSQLFile(t, tx, "../../migrations/1037_form_ui_bindings.sql")
	renameCheck(t, tx, `select (select label='现场帮助' and directory_id=1600 and isactive='N' from sys_command_binding where command_key='WIKI')
 and (select customized from xhsky_form_upgrade_property where relation_name='sys_command_binding' and record_id=1600 and property='label')
 and (select component_key='managed-page' and props->>'target_id'='150021' from sys_form_ui_binding where sys_table_id=150004 and slot='page')
 and (select nav_view_table_id=150021 from sys_directory where id=1980712)
 and (select sys_dw_link='/downloads/site.zip' and sys_dw_img='/assets/custom.svg' from sys_dw_tools where id=1980713)
 and (select revision=17 from a_config_revision where kind='f502' and object_id=1980713)
 and (select view_id=-1980713 from xhsky_default_view where user_id=1 and table_name='sys_dw_tools')
 and (select props->>'source_id'='150004' from sys_form_ui_binding where component_key='download-tools')`)
}
