package published

import "encoding/json"

// SGRADE is a live authorization value embedded by the legacy grade callback.
// Preserve all other field properties, including invalid JSON for validation.
func publicationRowSQL(table string) string {
	if table != "sys_column" && table != "ad_v_column" {
		return "to_jsonb(t)"
	}
	return `jsonb_set(to_jsonb(t),'{props}',to_jsonb(case
 when coalesce(t.props,'')='' then '{}'
 when pg_input_is_valid(t.props,'jsonb') then case
  when jsonb_typeof(t.props::jsonb)='object' then (t.props::jsonb-'sgrade')::text
  else t.props end
 else t.props end))`
}

// Only the snapshot carries point-in-time evidence of registered storage.
// The draft and runtime projections still compare their actual metadata rows.
func snapshotRowSQL(table string) string {
	row := publicationRowSQL(table)
	if table != "sys_column" {
		return row
	}
	return "(" + row + ` || case when t.sys_table_id >= 1000000 and t.isactive='Y'
 and lower(t.dbname) in ('id','sys_client_id','sys_org_id') then jsonb_build_object('xhsky_physical',exists (
 select from public.sys_table f join pg_attribute a
 on a.attrelid=to_regclass('public.'||quote_ident(lower(f.name)))
 where f.id=t.sys_table_id and a.attname=lower(t.dbname) and a.attnum>0 and not a.attisdropped))
 else '{}'::jsonb end)`
}

// Normalize old audit snapshots too, without rewriting their historical content.
func normalizePolicyProperties(table string, row map[string]any) {
	if table != "sys_column" && table != "ad_v_column" {
		return
	}
	raw := text(row["props"])
	properties := map[string]any{}
	if raw != "" && json.Unmarshal([]byte(raw), &properties) != nil {
		return
	}
	if properties == nil {
		return
	}
	delete(properties, "sgrade")
	encoded, _ := json.Marshal(properties)
	row["props"] = string(encoded)
}
