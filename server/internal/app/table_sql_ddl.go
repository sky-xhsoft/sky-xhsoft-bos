package app

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	"xh-sky/server/migrations"
)

// Only the draft generator supplies statements to the execution endpoint.
// The database catalog renderer is used exclusively for inspection.
type tableSQLDefinition struct {
	Name        string
	Fields      []tableSQLField
	Columns     []string
	Constraints []string
	Indexes     []string
}

func sqlIdentifier(name string) string { return pgx.Identifier{name}.Sanitize() }
func sqlTableName(name string) string  { return pgx.Identifier{"public", name}.Sanitize() }
func (d tableSQLDefinition) render() (string, string) {
	sort.Strings(d.Constraints)
	sort.Strings(d.Indexes)
	parts := append(append([]string{}, d.Columns...), d.Constraints...)
	create := "CREATE TABLE " + sqlTableName(d.Name) + " (\n  " + strings.Join(parts, ",\n  ") + "\n);"
	for _, index := range d.Indexes {
		create += "\n" + strings.TrimSuffix(index, ";") + ";"
	}
	return create, "DROP TABLE " + sqlTableName(d.Name) + ";"
}

var sqlColumnName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)
var sqlTypePattern = regexp.MustCompile(`^(NUMBER|NUMERIC|DECIMAL|VARCHAR2|VARCHAR|CHAR|NVARCHAR2)(?:\((\d+)(?:,\s*(\d+))?\))?$`)
var sqlNumericLiteral = regexp.MustCompile(`^[+-]?\d+(?:\.\d+)?$`)

func tableSQLType(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	switch s {
	case "DATETIME", "TIMESTAMP", "TIMESTAMPTZ":
		return "timestamp with time zone", nil
	case "DATE":
		return "date", nil
	case "DATENUMBER", "BIGINT", "INTEGER", "INT":
		return "bigint", nil
	case "CLOB", "NCLOB", "TEXT":
		return "text", nil
	case "BLOB", "BYTEA":
		return "bytea", nil
	case "BOOLEAN":
		return "boolean", nil
	}
	m := sqlTypePattern.FindStringSubmatch(s)
	if m == nil {
		return "", fail(422, "无法映射字段类型："+raw)
	}
	n, _ := strconv.Atoi(m[2])
	scale, _ := strconv.Atoi(m[3])
	switch m[1] {
	case "NUMBER", "NUMERIC", "DECIMAL":
		if n > 1000 || scale > n || (m[2] != "" && n < 1) {
			return "", fail(422, "字段精度无效："+raw)
		}
		if m[3] != "" && scale > 0 {
			return fmt.Sprintf("numeric(%d,%d)", n, scale), nil
		}
		if n > 18 {
			return fmt.Sprintf("numeric(%d,0)", n), nil
		}
		return "bigint", nil
	default:
		if n < 1 || n > 10485760 {
			return "", fail(422, "字段长度无效："+raw)
		}
		if m[1] == "CHAR" {
			return fmt.Sprintf("character(%d)", n), nil
		}
		return fmt.Sprintf("character varying(%d)", n), nil
	}
}
func tableSQLDefault(raw, typ string) (string, error) {
	if raw == "" || strings.HasPrefix(raw, "=") || strings.HasPrefix(raw, "$") {
		return "", nil
	}
	if strings.EqualFold(raw, "null") &&
		(typ == "bigint" || strings.HasPrefix(typ, "numeric") || typ == "date" || strings.Contains(typ, "timestamp")) {
		return "", nil
	}
	if typ == "date" && (strings.EqualFold(raw, "sysdate") || strings.EqualFold(raw, "current_date")) {
		return "CURRENT_DATE", nil
	}
	if strings.Contains(typ, "timestamp") && (strings.EqualFold(raw, "sysdate") || strings.EqualFold(raw, "now()")) {
		return "now()", nil
	}
	if typ == "bigint" || strings.HasPrefix(typ, "numeric") {
		if !sqlNumericLiteral.MatchString(raw) {
			return "", fail(422, "无法映射数值默认值："+raw)
		}
		if typ == "bigint" {
			if _, err := strconv.ParseInt(strings.TrimPrefix(raw, "+"), 10, 64); err != nil {
				return "", fail(422, "整数默认值超出范围或含小数："+raw)
			}
		}
		return raw, nil
	}
	// DEFAULTVALUE is a business literal, never arbitrary SQL or an Oracle expression.
	return "'" + strings.ReplaceAll(raw, "'", "''") + "'", nil
}
func sqlKeys(keys []string) string {
	quoted := make([]string, len(keys))
	for i, key := range keys {
		quoted[i] = sqlIdentifier(key)
	}
	return "(" + strings.Join(quoted, ", ") + ")"
}
func sqlDeleteAction(action string) string {
	switch strings.ToUpper(action) {
	case "CASCADE", "CASCASE", "C":
		return " ON DELETE CASCADE"
	case "SETNULL", "SET NULL", "N":
		return " ON DELETE SET NULL"
	case "SETDEFAULT", "SET DEFAULT", "D":
		return " ON DELETE SET DEFAULT"
	case "RESTRICT", "R":
		return " ON DELETE RESTRICT"
	}
	return ""
}

// resolveDraftSQLTable uses the editable definition, not published runtime metadata.
func resolveDraftSQLTable(ctx context.Context, tx pgx.Tx, id int64) (string, error) {
	seen := map[int64]bool{}
	for !seen[id] {
		seen[id] = true
		var name string
		var real int64
		err := tx.QueryRow(ctx, `select lower(name),coalesce(realtable_id,0) from public.sys_table where id=$1`, id).Scan(&name, &real)
		if err != nil {
			return "", err
		}
		if real == 0 || real == id {
			registry, err := meta.TransactionRegistry(ctx, tx)
			if err != nil {
				return "", err
			}
			return registry.Storage(name), nil
		}
		id = real
	}
	return "", fail(422, "真实表定义存在循环")
}
func draftTableSQL(ctx context.Context, tx pgx.Tx, id int64, name string, existing map[string]bool) (tableSQLDefinition, error) {
	d := tableSQLDefinition{Name: name}
	var err error
	var pk, ak int64
	if err = tx.QueryRow(ctx, `select coalesce(pk_column_id,0),coalesce(ak_column_id,0) from public.sys_table where id=$1`, id).Scan(&pk, &ak); err != nil {
		return d, err
	}
	rows, err := tx.Query(ctx, `select c.id,coalesce(c.dbname,''),coalesce(c.coltype,''),coalesce(c.nullable,'Y'),
 coalesce(c.defaultvalue,''),coalesce(c.obtainmanner,''),coalesce(c.isak,'N'),coalesce(c.ref_column_id,0),
 coalesce(rc.dbname,''),coalesce(rc.sys_table_id,0),
 coalesce(c.xhsky_source->>'multiple','false')='true',coalesce(c.description,'')
 from public.sys_column c left join public.sys_column rc on rc.id=c.ref_column_id and rc.isactive='Y'
 where c.sys_table_id=$1 and c.isactive='Y'
 order by c.orderno nulls last,c.id`, id)
	if err != nil {
		return d, err
	}
	// Close rows before resolving FK tables on the same transaction connection.
	type fk struct {
		key, ref string
		table    int64
	}
	var fks []fk
	var unique []string
	var primary []string
	var keys []string
	for rows.Next() {
		var cid, rid, tid int64
		var name, raw, nullable, def, obtain, isak, ref, label string
		var multiple bool
		if err = rows.Scan(&cid, &name, &raw, &nullable, &def, &obtain, &isak, &rid, &ref, &tid, &multiple, &label); err != nil {
			break
		}
		key, physical := meta.PhysicalColumn(name)
		if !physical {
			continue
		}
		name = key
		if existing[name] && (!migrations.SensitiveColumn(name) || migrations.ExistingSensitiveColumn(d.Name, name, cid)) {
			continue
		}
		// The table creation callback supplies these two columns on user forms.
		// Custom field names still pass the reserved-prefix check at registration.
		boundaryColumn := id >= meta.FirstUserTableID && meta.IsIsolationColumn(name)
		isPK := cid == pk || (pk == 0 && obtain == "pk")
		if boundaryColumn && (!strings.EqualFold(strings.TrimSpace(raw), "number(10)") || nullable != "Y" || isPK) {
			err = fail(422, "隔离字段须为可空的 number(10)："+name)
			break
		}
		if migrations.SensitiveColumn(name) || len(name) > 63 || (catalog.ReservedFormPrefix(name) && !boundaryColumn) {
			err = fail(422, "不能生成受限字段："+name)
			break
		}
		typ, e := tableSQLType(raw)
		if e != nil {
			err = e
			break
		}
		value, e := tableSQLDefault(def, typ)
		if e != nil {
			err = e
			break
		}
		col := sqlIdentifier(name) + " " + typ
		if existing == nil && isPK && obtain == "pk" && typ == "bigint" {
			col += " GENERATED BY DEFAULT AS IDENTITY"
		} else if value != "" {
			col += " DEFAULT " + value
		}
		if existing == nil && (nullable == "N" || isPK) {
			col += " NOT NULL"
		}
		if isPK {
			primary = append(primary, name)
		} else if cid == ak || isak == "Y" {
			unique = append(unique, name)
		}
		d.Fields = append(d.Fields, tableSQLField{Name: name, Label: label})
		d.Columns = append(d.Columns, col)
		keys = append(keys, name)
		if !multiple && rid > 0 && tid > 0 && sqlColumnName.MatchString(ref) {
			fks = append(fks, fk{name, strings.ToLower(ref), tid})
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return d, err
	}
	if existing != nil {
		return d, nil
	}
	if len(d.Columns) == 0 {
		return d, fail(422, "当前定义没有启用的真实字段")
	}
	if len(primary) == 0 {
		return d, fail(422, "主键未指向启用的真实字段")
	}
	d.Constraints = append(d.Constraints, "PRIMARY KEY "+sqlKeys(primary))
	for _, key := range unique {
		pair := []string{key}
		for _, k := range keys {
			if k == "sys_client_id" && key != k {
				pair = append(pair, k)
			}
		}
		d.Constraints = append(d.Constraints, "UNIQUE "+sqlKeys(pair))
	}
	for _, f := range fks {
		target, e := resolveDraftSQLTable(ctx, tx, f.table)
		if e != nil {
			return d, e
		}
		// Identity views expose the primary key of their backing table. PostgreSQL
		// requires the FK to reference the relation that owns the unique constraint.
		if migrations.SensitiveColumn(f.ref) || migrations.ForbiddenTable(target) {
			return d, fail(422, "不能引用受限表或敏感字段")
		}
		if backing := viewIDStorage[target]; f.ref == "id" && backing != "" {
			target = backing
		}
		d.Constraints = append(d.Constraints, "FOREIGN KEY "+sqlKeys([]string{f.key})+" REFERENCES "+sqlTableName(target)+
			" "+sqlKeys([]string{f.ref})+" ON DELETE NO ACTION")
	}
	return d, nil
}

func databaseTableSQL(ctx context.Context, tx pgx.Tx, name string) (tableSQLDefinition, error) {
	d := tableSQLDefinition{Name: name}
	var oid uint32
	err := tx.QueryRow(ctx, `select c.oid from pg_catalog.pg_class c join pg_catalog.pg_namespace n on n.oid=c.relnamespace
 where n.nspname='public' and c.relname=$1 and c.relkind in ('r','p','v','m','f')`, name).Scan(&oid)
	if err == pgx.ErrNoRows {
		return d, fail(422, "数据库中不存在该物理表")
	}
	if err != nil {
		return d, err
	}
	rows, err := tx.Query(ctx, `select a.attname,pg_catalog.format_type(a.atttypid,a.atttypmod),a.attnotnull,
 coalesce(pg_catalog.pg_get_expr(v.adbin,v.adrelid),''),a.attidentity::text,a.attgenerated::text,
 coalesce(s.seqstart,1),coalesce(s.seqincrement,1),coalesce(s.seqcache,1),coalesce(s.seqcycle,false)
 from pg_catalog.pg_attribute a left join pg_catalog.pg_attrdef v on v.adrelid=a.attrelid and v.adnum=a.attnum
 left join pg_catalog.pg_sequence s on a.attidentity<>'' and s.seqrelid=
 pg_catalog.pg_get_serial_sequence(pg_catalog.format('%I.%I','public',$2::text),a.attname)::regclass
 where a.attrelid=$1 and a.attnum>0 and not a.attisdropped order by a.attnum`, oid, name)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var key, typ, def, identity, generated string
		var required, cycle bool
		var start, increment, cache int64
		if err = rows.Scan(&key, &typ, &required, &def, &identity, &generated, &start, &increment, &cache, &cycle); err != nil {
			break
		}
		col := sqlIdentifier(key) + " " + typ
		if identity != "" {
			mode := "BY DEFAULT"
			if identity == "a" {
				mode = "ALWAYS"
			}
			col += " GENERATED " + mode + " AS IDENTITY"
			var options []string
			if start != 1 {
				options = append(options, fmt.Sprintf("START WITH %d", start))
			}
			if increment != 1 {
				options = append(options, fmt.Sprintf("INCREMENT BY %d", increment))
			}
			if cache != 1 {
				options = append(options, fmt.Sprintf("CACHE %d", cache))
			}
			if cycle {
				options = append(options, "CYCLE")
			}
			if len(options) > 0 {
				col += " (" + strings.Join(options, " ") + ")"
			}
		} else if generated != "" {
			mode := "STORED"
			if generated == "v" {
				mode = "VIRTUAL"
			}
			col += " GENERATED ALWAYS AS (" + def + ") " + mode
		} else if def != "" {
			col += " DEFAULT " + def
		}
		if required {
			col += " NOT NULL"
		}
		d.Columns = append(d.Columns, col)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return d, err
	}
	rows, err = tx.Query(ctx, `select k.contype::text,
 array(select a.attname from unnest(k.conkey) with ordinality x(num,ord)
 join pg_catalog.pg_attribute a on a.attrelid=k.conrelid and a.attnum=x.num order by x.ord),
 coalesce(n.nspname,''),coalesce(t.relname,''),
 array(select a.attname from unnest(k.confkey) with ordinality x(num,ord)
 join pg_catalog.pg_attribute a on a.attrelid=k.confrelid and a.attnum=x.num order by x.ord),
 k.confdeltype::text,k.confupdtype::text,k.confmatchtype::text,k.condeferrable,k.condeferred,k.convalidated,
 pg_catalog.pg_get_constraintdef(k.oid,true)
 from pg_catalog.pg_constraint k left join pg_catalog.pg_class t on t.oid=k.confrelid
 left join pg_catalog.pg_namespace n on n.oid=t.relnamespace where k.conrelid=$1 and k.contype<>'n'`, oid)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var kind, schema, target, del, upd, match, definition string
		var keys, refs []string
		var deferred, initial, valid bool
		if err = rows.Scan(&kind, &keys, &schema, &target, &refs, &del, &upd, &match, &deferred, &initial, &valid, &definition); err != nil {
			break
		}
		switch kind {
		case "p":
			definition = "PRIMARY KEY " + sqlKeys(keys)
		case "u":
			// Preserve NULLS NOT DISTINCT and other catalog options verbatim.
			if !strings.Contains(definition, "NULLS NOT DISTINCT") && !strings.Contains(definition, "INCLUDE") {
				definition = "UNIQUE " + sqlKeys(keys)
			}
		case "f":
			definition = "FOREIGN KEY " + sqlKeys(keys) + " REFERENCES " + pgx.Identifier{schema, target}.Sanitize() + " " + sqlKeys(refs)
			if match == "f" {
				definition += " MATCH FULL"
			}
			if upd != "a" {
				definition += strings.Replace(sqlDeleteAction(upd), "ON DELETE", "ON UPDATE", 1)
			}
			definition += sqlDeleteAction(del)
		}
		if kind == "p" || kind == "u" || kind == "f" {
			if deferred {
				definition += " DEFERRABLE"
				if initial {
					definition += " INITIALLY DEFERRED"
				}
			}
			if !valid {
				definition += " NOT VALID"
			}
		}
		d.Constraints = append(d.Constraints, definition)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return d, err
	}
	rows, err = tx.Query(ctx, `select pg_catalog.pg_get_indexdef(i.indexrelid) from pg_catalog.pg_index i
 where i.indrelid=$1 and not exists(select 1 from pg_catalog.pg_constraint k where k.conindid=i.indexrelid)`, oid)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var def string
		if err = rows.Scan(&def); err != nil {
			return d, err
		}
		d.Indexes = append(d.Indexes, def)
	}
	return d, rows.Err()
}
