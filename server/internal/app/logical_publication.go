package app

import (
	"context"
	"xh-sky/server/internal/meta"
)

// genericLogicalTarget is the real table of a logical publication served by the
// generic adapter. A logical table over a domain-owned relation (REALTABLE_ID such
// as the command and parameter views) keeps its module adapter instead.
func genericLogicalTarget(real string) string {
	if real != "" && meta.OrdinaryLogicalTarget(real) {
		return real
	}
	return ""
}

func (a *App) checkLogicalModel(ctx context.Context, m *Model) error {
	real := genericLogicalTarget(m.RealTable)
	if real == "" {
		return nil
	}
	var tid int64
	var multiple bool
	err := a.db(ctx).QueryRow(ctx, `select t.id,exists(select 1 from xhsky_meta_runtime.sys_column c
 where c.sys_table_id in(t.id,$2) and c.isactive='Y'
 and (c.ref_column_id is not null or coalesce(c.xhsky_source->>'reference_table','0')<>'0')
 and (coalesce(c.xhsky_source->>'multiple','false')='true'
 or lower(c.displaytype) in('popup-multi','checkbox-group','multiselect','obj_popup-multi','obj_checkbox-group','obj_multiselect')))
 from xhsky_meta_runtime.sys_table t where lower(t.name)=$1`, real, m.ID).Scan(&tid, &multiple)
	if err != nil {
		return err
	}
	if multiple {
		return fail(422, "多值引用存储需要专用适配器，不能使用通用逻辑表发布")
	}
	if m.Tree != nil {
		tree, err := a.treeDefinition(ctx, tid)
		if err != nil {
			return err
		}
		if tree == nil || *tree != *m.Tree {
			return fail(422, "逻辑表树字段须与真实表已发布的树字段一致")
		}
	}
	return nil
}
