package store_test

import "testing"

func TestReferenceConfigurationUpgrade(t *testing.T) {
	tx := renameTestTx(t)
	renameExec(t, tx, `drop function public.xhsky_reference_compat(jsonb);
		drop table public.sys_reference_label_field,public.xhsky_reference_label_policy,public.xhsky_reference_source_legacy;
		alter table public.sys_table drop column reference_label_configured;
		alter table public.sys_column drop column reference_source_key,drop column reference_target_table_id,drop column reference_parent_column_id;
		create temporary table f503_old_refs as select id,xhsky_source,filter,ref_column_id from public.sys_column;
		create temporary table f503_old_dk as select id,dk_column_id from public.sys_table`)
	renameSQLFile(t, tx, "../../migrations/1038_reference_configuration.sql")
	renameCheck(t, tx, `select
		not exists(select id,xhsky_source,filter,ref_column_id from public.sys_column except all table f503_old_refs)
		and not exists(select id,dk_column_id from public.sys_table except all table f503_old_dk)
		and (select reference_source_key='grade.tables' and reference_target_table_id=10010 from sys_column where id=67422)
		and (select reference_source_key='grade.columns' and reference_parent_column_id=67422 from sys_column where id=67423)
		and (select reference_source_key='workflow.phase_instances' from sys_column where id=131018)
		and (select reference_source_key='workflow.phase_instances' from sys_column where id=63283)
		and not exists (
		 select p.form_name,p.field_names from public.xhsky_reference_label_policy p where p.form_name<>''
		 except
		 select lower(t.name),array_agg(lower(c.dbname) order by l.position)
		 from public.sys_reference_label_field l join public.sys_table t on t.id=l.sys_table_id
		 join public.sys_column c on c.id=l.sys_column_id group by t.name
		)`)
}
