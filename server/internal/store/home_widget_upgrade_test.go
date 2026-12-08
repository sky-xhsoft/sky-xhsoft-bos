package store_test

import "testing"

func TestHomeWidgetExistingInstallation(t *testing.T) {
	tx := renameTestTx(t)
	// 1045 predates 1064, which merged the navigation fields into url.
	renameExec(t, tx, `alter table public.sys_directory add column nav_portal_id bigint,add column nav_report_id bigint,
 add column nav_view_table_id bigint,add column nav_layout_id bigint;
alter table public.sys_subsystem add column nav_portal_id bigint,add column nav_report_id bigint,
 add column nav_view_table_id bigint,add column nav_layout_id bigint;
 create table public.a_home_layout(actor_id bigint primary key,components jsonb not null);
update sys_table set url='page:portal' where id=150021;
update sys_subsystem set mlink='table:sys_portal',url='https://example.invalid/legacy'
 where id=(select c.sys_subsystem_id from sys_table t join sys_tablecategory c on c.id=t.sys_tablecategory_id where t.id=150021);
insert into sys_directory(id,name,description,url,sys_tablecategory_id,isactive)
 select 945081,'F508_LEGACY_PORTAL','旧门户','page:portal',sys_tablecategory_id,'Y' from sys_table where id=150021;
insert into a_home_layout(actor_id,components) values(1,'["inbox",{"key":"notice"}]');
insert into sys_announcement(sys_client_id,title,status) values(1,'F508 存量公告','published');`)
	renameSQLFile(t, tx, "../../migrations/1045_home_widgets.sql")
	renameExec(t, tx, `insert into sys_portal_layout(portal_id,user_id,components)
 values(190752,1,'[{"key":"inbox","width":12,"height":"standard","visible":true}]');`)
	// The go-test template has already run 1068; its pre-1068 upgrade path is
	// covered by TestPortalBlocksMigration. Re-run the retirement step here to
	// verify the 1045 objects are cleaned up on the current installed schema.
	renameSQLFile(t, tx, "../../migrations/1069_retire_home_widgets.sql")
	renameCheck(t, tx, `select to_regclass('public.sys_home_widget') is null
 and to_regclass('public.a_home_layout') is null
 and not exists(select from sys_form_ui_binding where id=188103)
 and not exists(select from sys_form_ui_binding where component_key='home-widget-settings')
 and (select url is null from sys_table where id=150021)
 and (select nav_view_table_id=150021 and url is null from sys_directory where id=945081)
 and (select nav_view_table_id=150021 and mlink='table:sys_portal' and url='https://example.invalid/legacy'
      from sys_subsystem where mlink='table:sys_portal')
 and exists(select from sys_portal where id=190752 and name='WORK_HOME')
 and exists(select from sys_portal_block where portal_id=190752 and block_key='inbox' and component_key='inbox')
 and exists(select from sys_portal_block where portal_id=190752 and block_key='notice' and kind='list')
 and exists(select from sys_portal_layout where portal_id=190752 and user_id=1)
 and exists(select from sys_announcement where title='F508 存量公告')`)
}
