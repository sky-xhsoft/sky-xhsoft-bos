package meta

const (
	GradeTableSource    = "grade.tables"
	GradeColumnSource   = "grade.columns"
	PhaseInstanceSource = "workflow.phase_instances"
)

// ReferenceSourceTarget defines the target contract for each registered source.
// The phase target supplies labels. The selected value is a phase instance ID.
func ReferenceSourceTarget(key string) string {
	switch key {
	case GradeTableSource:
		return "sys_table"
	case GradeColumnSource:
		return "sys_column"
	case PhaseInstanceSource:
		return "au_phase"
	}
	return ""
}

// ReferenceLabelColumnsSQL resolves the ordered fallback columns for form t.
const ReferenceLabelColumnsSQL = `CASE WHEN t.reference_label_configured IS TRUE THEN
   array(select lower(c.dbname) from xhsky_meta_runtime.sys_reference_label_field l
       join xhsky_meta_runtime.sys_column c on c.id=l.sys_column_id and c.sys_table_id=t.id
       where l.sys_table_id=t.id order by l.position)
 ELSE coalesce(
   (select field_names from public.xhsky_reference_label_policy where form_name=lower(t.name)),
   (select field_names from public.xhsky_reference_label_policy where form_name='')
 ) END`
