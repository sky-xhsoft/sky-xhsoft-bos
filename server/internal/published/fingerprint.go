package published

import (
	"context"
	"strings"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// Fingerprint avoids transferring the complete snapshot for test fixture no-ops.
// Volatile receipts and audit timestamps have the same exclusion as Diff.
func Fingerprint(ctx context.Context, db security.DB) (string, error) {
	rows, err := db.Query(ctx,
		"select relname from pg_class c join pg_namespace n on n.oid=c.relnamespace where n.nspname='public' and relname=any($1)", meta.PublicationTables)
	if err != nil {
		return "", err
	}
	present := map[string]bool{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			rows.Close()
			return "", err
		}
		present[name] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return "", err
	}
	parts := []string{}
	for _, table := range meta.PublicationTables {
		if !present[table] {
			continue
		}
		excluded := append([]string{"creationdate", "modifieddate", "modifierid", "version"}, meta.VolatileConfigurationColumns(table)...)
		literal := []string{}
		for _, key := range excluded {
			literal = append(literal, "'"+key+"'")
		}
		expr := "(" + snapshotRowSQL(table) + "-array[" + strings.Join(literal, ",") + "])::text"
		parts = append(parts, "select '"+table+"' as name,md5(coalesce(string_agg("+expr+",'' order by "+expr+"),'')) as value from public."+meta.Quote(table)+" t")
	}
	var value string
	err = db.QueryRow(ctx, "select md5(string_agg(name||value,'' order by name)) from ("+strings.Join(parts, " union all ")+") hashes").Scan(&value)
	return value, err
}
