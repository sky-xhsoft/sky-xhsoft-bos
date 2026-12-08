package published

import (
	"context"

	"xh-sky/server/internal/security"
)

// FormPublished compares just this form and its fields, using the same policy
// property normalization as Capture. Live field grades do not require a publication.
func FormPublished(ctx context.Context, db security.DB, id int64) (bool, error) {
	var same bool
	// Stop each ancestry walk at its nearest explicit binding. UNION also
	// terminates a malformed cycle in an unpublished draft.
	ancestors := func(schema string) string {
		return `(select id,parent_table_id,sys_directory_id from ` + schema + `.sys_table where id=$1
			union select t.id,t.parent_table_id,t.sys_directory_id from ` + schema + `.sys_table t
			join ` + schema + `_path a on a.parent_table_id=t.id where coalesce(a.sys_directory_id,0)=0)`
	}
	err := db.QueryRow(ctx, `with recursive public_path as `+ancestors("public")+`,
		xhsky_meta_runtime_path as `+ancestors("xhsky_meta_runtime")+`
		select exists(select 1 from public.sys_table t join xhsky_meta_runtime.sys_table p using(id)
		left join public.sys_tablecategory c on c.id=t.sys_tablecategory_id
		left join xhsky_meta_runtime.sys_tablecategory pc on pc.id=p.sys_tablecategory_id
		left join public.sys_subsystem s on s.id=c.sys_subsystem_id
		left join xhsky_meta_runtime.sys_subsystem ps on ps.id=pc.sys_subsystem_id
		left join public.sys_directory d on d.id=(select sys_directory_id from public_path where sys_directory_id<>0)
		left join xhsky_meta_runtime.sys_directory pd on pd.id=(select sys_directory_id from xhsky_meta_runtime_path where sys_directory_id<>0)
		where t.id=$1 and (c.isactive,c.sys_subsystem_id,s.isactive,d.id,d.isactive,d.sys_table_id)
			is not distinct from (pc.isactive,pc.sys_subsystem_id,ps.isactive,pd.id,pd.isactive,pd.sys_table_id)
		and (to_jsonb(t)-array['creationdate','modifieddate','modifierid','version'])
			=(to_jsonb(p)-array['creationdate','modifieddate','modifierid','version']))
		and not exists(select 1 from
		  (select id,`+publicationRowSQL("sys_column")+` as definition from public.sys_column t where sys_table_id=$1) d
		  full join (select id,to_jsonb(c) as definition from xhsky_meta_runtime.sys_column c where sys_table_id=$1) p using(id)
		  where (d.definition-array['creationdate','modifieddate','modifierid','version'])
			  is distinct from (p.definition-array['creationdate','modifieddate','modifierid','version']))`, id).Scan(&same)
	return same, err
}
