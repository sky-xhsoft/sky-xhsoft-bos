package app

import (
	"context"
	"net/http"
	"strings"

	"xh-sky/server/internal/meta"
)

const treeRowLimit = 5000

type TreeConfig struct {
	Parent  string `json:"parent"`
	Summary string `json:"summary"`
}

// AD_TABLE_AM requires a self-PK reference and a YESNO summary field. The
// migrated YESNO group is 238; arbitrary SQL or legacy callback text is not run.
func (a *App) treeDefinition(ctx context.Context, id int64, draft ...bool) (*TreeConfig, error) {
	var enabled, valid bool
	var name string
	tree := &TreeConfig{}
	query := `select coalesce(t.istree,'N')='Y', lower(t.name),
 coalesce(lower(p.dbname),''), coalesce(lower(s.dbname),''),
 coalesce(pk.sys_table_id=t.id and pk.isactive='Y' and lower(pk.dbname)='id'
 and p.sys_table_id=t.id and p.isactive='Y' and p.ref_column_id=pk.id
 and s.sys_table_id=t.id and s.isactive='Y' and p.id<>s.id
 and exists(select 1 from xhsky_meta_runtime.sys_limitvalue_group g where g.id=s.sys_limitvalue_group_id
 and (g.id=238 or g.name='YESNO')),false)
 from xhsky_meta_runtime.sys_table t left join xhsky_meta_runtime.sys_column pk on pk.id=t.pk_column_id
 left join xhsky_meta_runtime.sys_column p on p.id=t.parent_column_id left join xhsky_meta_runtime.sys_column s on s.id=t.summary_column_id
 where t.id=$1`
	if len(draft) > 0 && draft[0] {
		query = strings.ReplaceAll(query, "xhsky_meta_runtime.", "public.")
	}
	err := a.db(ctx).QueryRow(ctx, query, id).Scan(&enabled, &name, &tree.Parent, &tree.Summary, &valid)
	if err != nil || !enabled {
		return nil, err
	}
	if !valid {
		return nil, fail(422, "树型结构必须设置本表的父节点字段（引用本表主键）和汇总标识字段（是否选项）")
	}
	// Unpublished SYS_TABLE drafts can be configured before their controlled migration.
	if meta.HasTable(name) && (meta.Check(name, tree.Parent) != nil || meta.Check(name, tree.Summary) != nil) {
		return nil, fail(422, "树型结构字段尚未发布")
	}
	return tree, nil
}

func treeReadable(m *Model, scene int) bool {
	if m.Tree == nil {
		return false
	}
	for _, key := range []string{m.Tree.Parent, m.Tree.Summary} {
		f := m.field(key)
		if f == nil || !f.Physical || f.Expr == "" || !bit(f.Mask, scene) {
			return false
		}
	}
	return true
}

func treeRequested(r *http.Request, m *Model) (bool, error) {
	value := r.URL.Query().Get("tree")
	if value == "" || value == "0" {
		return false, nil
	}
	if value != "1" {
		return false, fail(400, "树形查询参数无效")
	}
	scene := 4
	if r.URL.Query().Get("parent_table") != "" {
		scene = 5
	}
	if !treeReadable(m, scene) {
		return false, fail(422, "此表未启用可读的树型结构")
	}
	return true, nil
}

func treeLimitError() error { return fail(422, "树形结果超过5000条，请缩小查询范围") }
