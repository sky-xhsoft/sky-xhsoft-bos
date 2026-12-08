package catalog

import (
	"context"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

var formName = regexp.MustCompile("^[a-z][a-z0-9_]{0,62}$")

const formRenameReason = "变更物理表名需要迁移"

// t supplies the old name and form ID, from either the draft or the previous snapshot.
// A snapshot also contains unbuilt drafts. First registration is recorded separately.
const formHasPhysicalRelationSQL = `exists(select from pg_catalog.pg_class
	where relnamespace='public'::regnamespace and relname=lower(t.name) and relkind in ('r','p','v','m','f'))`
const formRenameLockedSQL = formHasPhysicalRelationSQL + ` or exists(select from public.xhsky_form_sharing_history where sys_table_id=t.id)`

func init() {
	published.RegisterValidator(validatePublishedFormNames)
}

func validatePublishedFormNames(ctx context.Context, tx pgx.Tx, candidate published.Snapshot) ([]published.Issue, error) {
	locked := formHasPhysicalRelationSQL
	required, err := published.RequiresFormSharingLedger(ctx, tx)
	if err != nil {
		return nil, err
	}
	if required {
		locked = formRenameLockedSQL
	}
	var previous map[int64]string
	err = tx.QueryRow(ctx, `select coalesce(jsonb_object_agg(t.id,t.name),'{}')
		from (select snapshot->'sys_table' as forms from public.xhsky_meta_published order by version desc limit 1) p
		cross join lateral jsonb_to_recordset(p.forms) as t(id bigint,name text)
		where `+locked).Scan(&previous)
	if err != nil {
		return nil, err
	}
	var issues []published.Issue
	for _, form := range candidate["sys_table"] {
		id, name := integer(form["id"]), value(form["name"])
		if old, ok := previous[id]; ok && !strings.EqualFold(old, name) {
			issues = append(issues, published.Issue{Table: name, Field: "name", RecordTable: "sys_table", RecordID: id,
				Reason: formRenameReason + "：" + old + " → " + name})
		}
	}
	return issues, nil
}

func ReservedFormPrefix(name string) bool {
	name = strings.ToLower(name)
	return strings.HasPrefix(name, "sys_") || strings.HasPrefix(name, "au_") || strings.HasPrefix(name, "re_")
}

func validateFormName(ctx context.Context, db security.DB, id int64, name string) error {
	// Existing installations may submit the original upper-case metadata name
	// with an edit. Only a new physical identifier needs the registration checks.
	var retained string
	if id != 0 {
		var locked bool
		err := db.QueryRow(ctx, `select t.name, `+formRenameLockedSQL+` from public.sys_table t where t.id=$1`, id).Scan(&retained, &locked)
		if err != nil {
			return err
		}
		if locked && !strings.EqualFold(retained, name) {
			return security.Conflict(formRenameReason + "：" + retained)
		}
	}
	if migrations.ForbiddenTable(name) {
		return security.Invalid("禁止登记系统内部表：" + name)
	}
	if id != 0 && strings.EqualFold(retained, name) {
		return nil
	}
	if !formName.MatchString(name) || ReservedFormPrefix(name) {
		return security.Invalid("表名须以小写字母开头，仅含小写字母、数字和下划线，最长63位，不能使用 SYS_/AU_/RE_ 前缀")
	}
	var taken bool
	err := db.QueryRow(ctx, `select exists(select 1 from public.sys_table where lower(name)=$1)
		or exists(select 1 from pg_catalog.pg_class where relnamespace='public'::regnamespace and lower(relname)=$1)`, name).Scan(&taken)
	if err == nil && taken {
		return security.Conflict("表名已登记或数据库已有同名对象")
	}
	return err
}

// FormTarget describes the draft's own public relation. Never redirect a DDL write to a logical target.
type FormTarget struct {
	Name, Kind, Restriction string
}

func DraftFormTarget(ctx context.Context, db security.DB, id int64) (FormTarget, error) {
	var t FormTarget
	var logical bool
	err := db.QueryRow(ctx, `select lower(t.name),coalesce(c.relkind::text,''),
		coalesce(t.realtable_id,0) <> 0 from public.sys_table t
		left join pg_catalog.pg_class c on c.relnamespace='public'::regnamespace and c.relname=lower(t.name)
		where t.id=$1`, id).Scan(&t.Name, &t.Kind, &logical)
	if err == pgx.ErrNoRows {
		return t, security.Missing("表定义不存在")
	}
	if err != nil {
		return t, err
	}
	r, err := meta.TransactionRegistry(ctx, db)
	if err != nil {
		return t, err
	}
	switch {
	case meta.FavoriteSource(t.Name) != "":
		t.Restriction = "virtual"
	case migrations.ForbiddenTable(t.Name):
		t.Restriction = "protected"
	case logical || r.RealTable(t.Name) != "" || (t.Kind != "" && t.Kind != "r" && t.Kind != "p"):
		t.Restriction = "unsupported"
	case !formName.MatchString(t.Name):
		t.Restriction = "unsupported"
	case t.Kind == "" && (id < meta.FirstUserTableID || ReservedFormPrefix(t.Name)):
		t.Restriction = "unsupported"
	}
	return t, nil
}

func (t FormTarget) AllowDefinitionDDL() error {
	switch t.Restriction {
	case "virtual":
		return security.Invalid("虚拟来源不支持表 SQL")
	case "protected":
		return security.Deny("内部表受保护，禁止生成和执行语句")
	case "unsupported":
		return security.Invalid("仅普通物理表支持建表或补列，系统表单仅支持补列")
	}
	return nil
}

func validateNewFormColumn(ctx context.Context, db security.DB, id int64, vals map[string]any) error {
	key, supplied := vals["dbname"]
	name := value(key)
	parent := integer(vals["sys_table_id"])
	if id != 0 {
		if !supplied && parent == 0 {
			return nil
		}
		var oldName string
		var oldParent int64
		if err := db.QueryRow(ctx, "select dbname,sys_table_id from public.sys_column where id=$1", id).Scan(&oldName, &oldParent); err != nil {
			return err
		}
		if parent == 0 {
			parent = oldParent
		}
		if !supplied {
			name = oldName
		}
		if strings.EqualFold(oldName, name) && oldParent == parent {
			return nil
		}
	}
	first, _, _ := strings.Cut(name, ";")
	if ReservedFormPrefix(first) {
		return security.Invalid("字段名不能使用 SYS_/AU_/RE_ 前缀")
	}
	if name == "" {
		return security.Invalid("字段名不能为空")
	}
	if _, physical := meta.PhysicalColumn(name); physical {
		if len(name) > 63 {
			return security.Invalid("物理字段名最长63位")
		}
		t, err := DraftFormTarget(ctx, db, parent)
		if err != nil {
			return err
		}
		if err := t.AllowDefinitionDDL(); err != nil {
			return err
		}
	}
	var duplicate bool
	err := db.QueryRow(ctx, `select exists(select 1 from public.sys_column where sys_table_id=$1 and lower(dbname)=lower($2) and id<>$3)`,
		parent, name, id).Scan(&duplicate)
	if err == nil && duplicate {
		return security.Conflict("本表已登记同名字段")
	}
	return err
}

// Published holds the sharing policy recorded at first physical registration.
type FormSharing struct {
	Props     string
	Shared    bool
	Published *bool
}

func DraftFormSharing(ctx context.Context, db security.DB, id int64) (FormSharing, error) {
	var f FormSharing
	err := db.QueryRow(ctx, `select coalesce(t.props,''),h.cross_tenant_shared from public.sys_table t
		left join public.xhsky_form_sharing_history h on h.sys_table_id=t.id where t.id=$1`, id).Scan(&f.Props, &f.Published)
	if err != nil {
		return f, err
	}
	f.Shared, err = meta.CrossTenantShared(f.Props)
	if err != nil {
		return f, security.Invalid(err.Error())
	}
	return f, nil
}

type formSharingOperation struct {
	id     int64
	shared bool
}
type sharingOperationKey struct{}

// WithFormSharingOperation is used only by the explicit table SQL operation.
// Bind intent to its form so nested saves cannot inherit it for another table.
func WithFormSharingOperation(ctx context.Context, id int64, shared bool) context.Context {
	return context.WithValue(ctx, sharingOperationKey{}, formSharingOperation{id, shared})
}

func mergeFormSharing(ctx context.Context, db security.DB, id int64, vals map[string]any) error {
	props, supplied := vals["props"]
	var shared bool
	if id >= meta.FirstUserTableID {
		current, err := DraftFormSharing(ctx, db, id)
		if err != nil {
			return err
		}
		shared = current.Shared
		if op, ok := ctx.Value(sharingOperationKey{}).(formSharingOperation); ok && op.id == id {
			shared = op.shared
		}
		if current.Published != nil && shared != *current.Published {
			return security.Conflict("表单已发布，变更跨租户共享标记需要迁移")
		}
	}
	if !supplied {
		return nil
	}
	merged, err := meta.WithFormSharing(value(props), shared)
	if err != nil {
		return security.Invalid(err.Error())
	}
	if merged != value(props) {
		vals["props"] = merged
	}
	return nil
}

// Restore just the two A10 definitions from the creation callback, keeping
// IDs of disabled definitions. Physical columns are added by the normal R plan.
func RestoreFormBoundaries(ctx context.Context, tx pgx.Tx, id, actor int64) error {
	if _, err := tx.Exec(ctx, `update public.sys_column set isactive='Y',modifierid=$2,modifieddate=now()
		where sys_table_id=$1 and lower(dbname) in ('sys_client_id','sys_org_id') and isactive is distinct from 'Y'`, id, actor); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `insert into public.sys_column
		(sys_table_id,dbname,name,description,orderno,coltype,nullable,mask,ref_column_id,obtainmanner,
		 modifiable,displaytype,isactive,isak,isdk,ownerid,modifierid,creationdate,modifieddate,xhsky_source)
		select t.id,f.key,upper(t.name)||'.'||f.key,f.label,f.ord,'number(10)','Y','0000000000',
			case when f.key='SYS_ORG_ID' then (select pk_column_id from public.sys_table where lower(name)='sys_org') end,
			f.obtain,'N','text','Y','N','N',$2,$2,now(),now(),'{"z_callback":"AD_TABLE_AC","physical":false}'::jsonb
		from public.sys_table t cross join (values ('SYS_CLIENT_ID','所属公司',1005,'byPage'),('SYS_ORG_ID','所属组织',1006,'object')) f(key,label,ord,obtain)
		where t.id=$1 and not exists(select from public.sys_column c where c.sys_table_id=t.id and lower(c.dbname)=lower(f.key))`, id, actor)
	return err
}

// Removing, deactivating, renaming or moving a standard field can all
// remove a boundary from the draft. All editors use this same check.
func validateBoundaryRemoval(ctx context.Context, db security.DB, id int64, vals map[string]any) error {
	if id == 0 {
		return nil
	}
	active, setsActive := vals["isactive"]
	name, setsName := vals["dbname"]
	owner, setsOwner := vals["sys_table_id"]
	disabling := setsActive && value(active) != "Y"
	if vals != nil && !disabling && !setsName && !setsOwner {
		return nil
	}
	var parent int64
	var key string
	err := db.QueryRow(ctx, "select coalesce(sys_table_id,0),lower(coalesce(dbname,'')) from public.sys_column where id=$1", id).Scan(&parent, &key)
	if err != nil {
		return err
	}
	if parent < meta.FirstUserTableID || !meta.IsIsolationColumn(key) {
		return nil
	}
	if vals != nil && !disabling && (!setsName || strings.EqualFold(value(name), key)) && (!setsOwner || integer(owner) == parent) {
		return nil
	}
	f, err := DraftFormSharing(ctx, db, parent)
	if err != nil {
		return err
	}
	if f.Published != nil {
		return security.Conflict("已发布的隔离字段需要通过迁移变更：" + key)
	}
	if !f.Shared {
		return security.Invalid("请先将表单标记为跨租户共享，再移除隔离字段：" + key)
	}
	return nil
}
