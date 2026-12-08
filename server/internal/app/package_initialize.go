package app

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

func (p *packageInstall) initialize(it b.Item) error {
	rec := p.records[it.Key]
	values := p.values(it)
	link := func(name string) int64 { return p.records[it.Refs[name]].id }
	switch it.Type {
	case "user", "group":
		table := "xhsky_" + it.Type
		id := p.bindings[it.Key]
		if id == 0 {
			id = rec.id
		}
		if id <= 0 || rec.id != 0 && id != rec.id {
			return fail(422, "请映射目标租户身份；已绑定的稳定键不可改指")
		}
		var valid bool
		if err := p.tx.QueryRow(p.ctx, "select exists(select from public."+table+" where id=$1 and sys_client_id=$2 and isactive)", id, p.subject.ClientID).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return fail(422, "目标身份不存在、停用或属于其他租户")
		}
		return p.remember(it, id, values)
	case "seed":
		if rec.previous != nil {
			if values["form"] != rec.previous["form"] {
				return fail(409, "枚举初值所属表不可变更")
			}
			return nil // Preserve local edits and deletions on every upgrade.
		}
		var name string
		if err := p.tx.QueryRow(p.ctx, `select lower(name) from xhsky_meta_runtime.sys_table where id=$1 and isactive='Y'`, link("form")).Scan(&name); err != nil {
			return err
		}
		if !meta.ValidIdentifier(name) || migrations.ForbiddenTable(name) {
			return fail(422, "初值目标不可用")
		}
		cols := slices.Sorted(maps.Keys(it.Values))
		for _, col := range cols {
			var valid bool
			if err := p.tx.QueryRow(p.ctx, `select exists(select from xhsky_meta_runtime.sys_column where sys_table_id=$1 and lower(dbname)=$2 and isactive='Y' and coalesce(ref_column_id,0)=0)`, link("form"), col).Scan(&valid); err != nil {
				return err
			}
			if !valid || migrations.SensitiveColumn(col) {
				return fail(422, "枚举初值字段不可用："+col)
			}
		}
		var enumKey string
		for _, form := range p.manifest.Items {
			if form.Key == it.Refs["form"] {
				enumKey = form.EnumKey
				break
			}
		}
		var taken bool
		if err := p.tx.QueryRow(p.ctx, "select exists(select from public."+meta.Quote(name)+" where sys_client_id=$1 and "+meta.Quote(enumKey)+"::text=$2)", p.subject.ClientID, it.Values[enumKey]).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fail(409, "目标租户已有同编码的非受管初值")
		}
		payload := maps.Clone(it.Values)
		payload["sys_client_id"] = strconv.FormatInt(p.subject.ClientID, 10)
		payload["sys_org_id"] = strconv.FormatInt(p.subject.OrgID, 10)
		cols = slices.Sorted(maps.Keys(payload))
		for i, col := range cols {
			cols[i] = meta.Quote(col)
		}
		fields := strings.Join(cols, ",")
		rel := "public." + meta.Quote(name)
		var id int64
		if err := p.tx.QueryRow(p.ctx, "insert into "+rel+" ("+fields+") select "+fields+" from jsonb_populate_record(null::"+rel+",$1::jsonb) returning id", payload).Scan(&id); err != nil {
			return err
		}
		return p.remember(it, id, values)
	case "membership":
		if rec.previous != nil {
			if !maps.Equal(rec.previous, values) {
				return fail(409, "成员映射不可改指")
			}
			return nil
		}
		if err := catalog.ChangeMembership(p.ctx, p.tx, p.subject.UserID, link("user"), link("group"), true); err != nil {
			return err
		}
		return p.remember(it, link("user"), values)
	case "grant":
		gid, did := link("group"), link("directory")
		var current string
		err := p.tx.QueryRow(p.ctx, `select permission::text from b_groupperm where group_id=$1 and sys_directory_id=$2`, gid, did).Scan(&current)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		if rec.previous != nil && (values["directory"] != rec.previous["directory"] || values["group"] != rec.previous["group"]) {
			return fail(409, "授权对象不可改指")
		}
		if current != values["permission"] {
			if current != rec.previous["permission"] {
				if it.Policy == "fail" {
					return fail(409, "本地目录授权存在冲突")
				}
				values["permission"] = rec.previous["permission"]
			} else {
				version, err := security.Version(p.ctx, p.tx)
				if err != nil {
					return err
				}
				perm, _ := strconv.Atoi(it.Values["permission"])
				if err = catalog.SavePermissions(p.ctx, p.tx, p.subject.UserID, gid, version.Policy, []catalog.Grant{{DirectoryID: did, Permission: perm}}, nil); err != nil {
					return err
				}
			}
		}
		return p.remember(it, did, values)
	default:
		return fmt.Errorf("未知初始化类型 %s", it.Type)
	}
}
