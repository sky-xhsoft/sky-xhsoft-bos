package store_test

import "testing"

func TestReportPrintExistingInstallation(t *testing.T) {
	tx := renameTestTx(t)
	// Recreate only this migration's inputs inside the rollback transaction.
	renameExec(t, tx, `drop table public.sys_form_print_binding,public.sys_report_navigation;
    alter table public.sys_table drop column report_menu_subsystem_id,drop column report_menu_category_id;
    drop function public.xhsky_report_print_compat(jsonb);
    delete from public.xhsky_form_upgrade_property where relation_name in ('sys_form_print_binding','sys_report_navigation');
    update public.xhsky_user set subsystems='系统管理, 报表中心,业务' where id=1;
    update public.sys_subsystem set name='原站自定义分析' where id=3;
    insert into re_report(id,sys_client_id,name,reporttype,sys_table_id,isactive,ismaster) values(9860601,1,'现场模板','O',10010,'Y','N');
    insert into ad_user_pref(sys_user_id,module,name,value) values(1,'f506.print','template','t9860601');`)
	renameSQLFile(t, tx, "../../migrations/1041_report_print_bindings.sql")
	renameCheck(t, tx, `select (select subsystems='系统管理,@subsystem/3,业务' from xhsky_user where id=1)
     and (select subsystem_id=3 and catalog_id=directory_id from sys_report_navigation)
     and (select count(*)=1 from sys_form_print_binding where sys_table_id=10010 and template_id=9860601 and use_kind='object' and inherited)
     and (select value='t9860601' from ad_user_pref where sys_user_id=1 and module='f506.print')
     and (select name='现场模板' from re_report where id=9860601)`)
}
