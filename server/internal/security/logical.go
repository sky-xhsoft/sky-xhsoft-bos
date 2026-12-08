package security

import (
	"context"
	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

// CheckPublication prevents edited REALTABLE_ID metadata from changing an already
// compiled storage target, including unexpected mappings on ordinary tables.
func (p Service) CheckPublication(ctx context.Context, table string) error {
	registry, err := meta.TransactionRegistry(ctx, p.DB)
	if err != nil {
		return err
	}
	if snap := readSnapshot(ctx); snap != nil {
		facts, ok := snap.tables[table]
		if !ok {
			return pgx.ErrNoRows
		}
		if facts.real != registry.RealTable(table) {
			return Invalid("实际数据库表映射与已发布定义不一致，请通过受控迁移发布")
		}
		return nil
	}
	var real string
	err = p.DB.QueryRow(ctx, `select coalesce(lower(r.name),'') from xhsky_meta_runtime.sys_table t
 left join xhsky_meta_runtime.sys_table r on r.id=t.realtable_id where lower(t.name)=$1`, table).Scan(&real)
	if err != nil {
		return err
	}
	if real != registry.RealTable(table) {
		return Invalid("实际数据库表映射与已发布定义不一致，请通过受控迁移发布")
	}
	return nil
}

func (p Service) Authorize(ctx context.Context, subject Subject, resource Resource, op Operation) (Decision, error) {
	registry, err := meta.TransactionRegistry(ctx, p.DB)
	if err != nil {
		return Decision{}, err
	}
	if !registry.HasTable(resource.Table) {
		return Decision{}, Missing("未发布的逻辑表")
	}
	if err := p.CheckPublication(ctx, resource.Table); err != nil {
		return Decision{}, err
	}
	d, err := p.authorizeOwn(ctx, subject, resource, op)
	if err != nil || !d.Allowed {
		return d, err
	}
	if real := registry.RealTable(resource.Table); real != "" {
		base, e := p.Authorize(ctx, subject, Resource{Table: real}, op)
		if e != nil {
			return Decision{}, e
		}
		d.Real = &base
		if !base.Allowed {
			d.Allowed = false
			d.Reason = "实际数据库表不允许此操作"
			return d, nil
		}
	}
	if resource.ObjectID != nil {
		s, e := LoadSubject(ctx, p.DB, subject.UserID)
		if e != nil {
			return d, e
		}
		where, args, e := p.Where(ctx, s, resource.Table, d, 1)
		if e != nil {
			return d, e
		}
		args = append([]any{*resource.ObjectID}, args...)
		e = p.DB.QueryRow(ctx, "select exists(select 1 from "+meta.DataRelation(ctx, resource.Table)+" where id=$1 AND "+where+")", args...).Scan(&d.Allowed)
		if e != nil {
			return d, e
		}
		if !d.Allowed {
			d.Reason = "记录不存在或不在允许范围内"
		}
	}
	return d, nil
}

func (p Service) Fields(ctx context.Context, s Subject, table string) (map[string]FieldCapability, error) {
	registry, err := meta.TransactionRegistry(ctx, p.DB)
	if err != nil {
		return nil, err
	}
	s.registry = registry
	fields, err := p.ownFields(ctx, s, table)
	if err != nil {
		return nil, err
	}
	if real := registry.RealTable(table); real != "" {
		base, err := p.ownFields(ctx, s, real)
		if err != nil {
			return nil, err
		}
		for key, cap := range fields {
			other := base[key]
			cap.Allowed = cap.Allowed && other.Allowed
			cap.Visible = cap.Visible && other.Visible
			cap.CreateWritable = cap.CreateWritable && other.CreateWritable
			cap.EditWritable = cap.EditWritable && other.EditWritable
			mask := []byte("0000000000")
			for i := range mask {
				if len(cap.Mask) == 10 && len(other.Mask) == 10 && cap.Mask[i] == '1' && other.Mask[i] == '1' {
					mask[i] = '1'
				}
			}
			cap.Mask = string(mask)
			cap.Visible = false
			for _, scene := range []int{0, 2, 4, 5, 6, 7, 8, 9} {
				cap.Visible = cap.Visible || cap.Allowed && mask[scene] == '1'
			}
			fields[key] = cap
		}
	}
	return fields, nil
}
