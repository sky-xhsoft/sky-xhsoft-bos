package store_test

import "testing"

// Reapply 1036 to a pre-card draft in a rollback-only package database.
// The storage and metadata IDs are deliberately shared with the installed catalog.
func TestFormRolesLegacyUpgrade(t *testing.T) {
	tx := renameTestTx(t)
	renameExec(t, tx, `drop function xhsky_legacy.cx3_refby_modes(),xhsky_legacy.list_option_style_demo();
 drop function public.xhsky_form_compat(jsonb),public.xhsky_form_callback(text,text,bigint),
 public.xhsky_form_role(text),public.xhsky_standard_form_display();
 drop view public.xhsky_form_legacy_field,public.xhsky_form_role_contract,public.xhsky_form_callback_contract;
 alter table public.sys_table drop column form_profile_id;
 drop table public.sys_form_profile,public.sys_form_role;
 delete from public.sys_column where id=187939;
 delete from public.xhsky_form_upgrade where migration='1036_form_roles_profiles.sql';
 delete from public.xhsky_form_upgrade_property where record_id=187939 and relation_name='sys_column';
 select set_config('xhsky.installing_seed','on',true);
 update public.sys_column set coltype='VARCHAR2(120)' where id=1470;
 update public.sys_column set coltype='VARCHAR2(725)' where id=1471;
 update public.sys_column set displaytype='xml' where id=63275;
 -- 1054 later records its own receipt for this property; replay 1036 without it.
 delete from public.xhsky_form_upgrade_property where record_id=63275 and relation_name='sys_column' and property='displaytype';
 update public.sys_column set displaytype='text' where id=63274;
 insert into public.sys_notice2(id,sys_client_id,no,msgtype,title,recipients,recipients_desc)
 values(9091036,1,'F501','1','F501','["sample"]','自定义内容');
 update public.sys_limitvalue set description='保留自定义标签' where id=186500038;
 create temporary table f501_options as select * from public.sys_limitvalue where sys_limitvalue_group_id in (238,110104,130100,186500,186801);
 create temporary table f501_edges as select * from public.sys_refbytable;
 -- The retired attachment ID has been reused by a different form.
 insert into public.sys_column(id,sys_table_id,dbname,description,comments,isactive) values
 (181125,10010,'SITE_ATTACHMENT','站点附件','file：文件链接，查看时可点击打开','N');`)
	renameSQLFile(t, tx, "../../migrations/1036_form_roles_profiles.sql")
	renameCheck(t, tx, `select (select coltype='VARCHAR2(1000)' from sys_column where id=1470)
 and (select coltype='VARCHAR2(725)' from sys_column where id=1471)
 and (select displaytype='textarea' from sys_column where id=63275)
 and (select displaytype='text' from sys_column where id=63274)
 and (select comments='file：文件链接，查看时可点击打开' from sys_column where id=181125)
 and (select recipients='["sample"]' and recipients_desc='自定义内容' from sys_notice2 where id=9091036)
 and not exists(table f501_options except all select * from public.sys_limitvalue)
 and not exists(table f501_edges except all select * from public.sys_refbytable)
 and (select count(*)=39 from public.sys_limitvalue where sys_limitvalue_group_id=186500)
 and (select count(*)=13 from public.sys_form_role where role_key in ('system.runtime','system.parameter'))
 and (select relation_id=3 from public.sys_form_role where role_key='catalog.table_sql')`)
	renameCheck(t, tx, `select projected #>> '{sys_column,0,comments}' like 'file：上传附件%'
 and projected #>> '{sys_refbytable,0,displaymode}'='T'
 and projected #> '{sys_refbytable,0,inlinemode}'='null'::jsonb
 from (select public.xhsky_form_compat('{"sys_table":[{"id":181800,"name":"T_CONTROL_DEMO"}],
 "sys_column":[{"id":181125,"sys_table_id":181800,"dbname":"ATTACHMENT","comments":"file：文件链接，查看时可点击打开"}],
 "sys_refbytable":[{"id":40,"inlinemode":"T"}]}') as projected) historical`)
}
