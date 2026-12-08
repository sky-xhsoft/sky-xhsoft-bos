package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

func (a *App) referenceInputs(r *http.Request, m *Model, body map[string]any) (map[string]any, error) {
	values := map[string]any{}
	for key, value := range body {
		parts := strings.Split(strings.ToLower(key), "__")
		if len(parts) == 1 {
			values[key] = value
			continue
		}
		if len(parts) != 2 {
			return nil, fail(422, "引用输入格式无效")
		}
		f := m.field(parts[0])
		if f == nil || f.Reference == 0 {
			return nil, fail(403, "引用字段不可写")
		}
		registry, err := meta.TransactionRegistry(r.Context(), a.db(r.Context()))
		if err != nil {
			return nil, err
		}
		target := registry.TableName(f.targetID())
		tm, err := a.model(r.Context(), target)
		if err != nil {
			return nil, err
		}
		ak := tm.AK
		if ak == "" {
			ak = "name"
		}
		if parts[1] != ak {
			return nil, fail(422, "仅接受引用表AK编码输入；DK描述不可反查")
		}
		if _, exists := body[parts[0]]; exists {
			return nil, fail(422, "引用ID与编码不能同时提交")
		}
		values[parts[0]] = map[string]any{"ak": value}
	}
	return values, nil
}

func (a *App) resolveMutationReferences(r *http.Request, tx pgx.Tx, m *Model, id int64, values map[string]any) error {
	record := map[string]any{}
	if id != 0 {
		var raw []byte
		// Already locked/authorized by checkMutation; never return this full row.
		if err := tx.QueryRow(r.Context(), "select row_to_json(t) from "+meta.Quote(m.Name)+" t where id=$1", id).Scan(&raw); err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &record); err != nil {
			return err
		}
	}
	for key, value := range values {
		record[key] = value
	}
	visiting, done := map[string]bool{}, map[string]bool{}
	var resolve func(Field) error
	resolve = func(f Field) error {
		configOrg := configurationOrgField(&f, f.ReferenceName)
		if configOrg && (values[f.Key] == nil || str(values[f.Key]) == "" || str(values[f.Key]) == "0") {
			return nil
		}
		if done[f.Key] || (meta.IsIsolationColumn(f.Key) && !configOrg && !(m.Name == "sys_users" && f.Key == "sys_org_id")) {
			return nil
		}
		if visiting[f.Key] {
			return fail(422, "引用动态条件存在循环")
		}
		visiting[f.Key] = true
		for _, key := range f.ReferenceParents {
			if parent := m.field(key); parent != nil && parent.Reference > 0 {
				if err := resolve(*parent); err != nil {
					return err
				}
			}
		}
		delete(visiting, f.Key)
		done[f.Key] = true
		value, provided := values[f.Key]
		// A changed parent must also revalidate a retained dependent reference.
		for _, key := range f.ReferenceParents {
			if _, changed := values[key]; changed && !provided {
				value, provided = record[f.Key], true
			}
		}
		if f.Reference == 0 || !provided || value == nil || value == "" {
			return nil
		}
		resolved, err := a.resolveReferenceValue(r, f, record, value)
		if err != nil {
			return err
		}
		if _, changed := values[f.Key]; changed {
			values[f.Key] = resolved
		}
		record[f.Key] = resolved
		return nil
	}
	for _, f := range m.Fields {
		if err := resolve(f); err != nil {
			return err
		}
	}
	return nil
}
