package security

import (
	"context"
	"encoding/json"
	"xh-sky/server/internal/meta"
)

type DirectoryEdge struct {
	Table string `json:"table"`
	Key   string `json:"foreign_key"`
}

// DirectoryPath resolves a unique published master/detail path, never an
// arbitrary FK with a similar name. Ambiguity and cycles are definition errors.
func (p Service) DirectoryPath(ctx context.Context, clientID int64, root, target string) ([]DirectoryEdge, error) {
	registry, err := meta.TransactionRegistry(ctx, p.DB)
	if err != nil {
		return nil, err
	}
	if snap := readSnapshot(ctx); snap != nil && snap.subject.ClientID == clientID {
		return ResolveDirectoryPathWithFields(registry.HasColumn, snap.graph, root, target)
	}
	rows, err := p.DB.Query(ctx, directoryGraphSQL, clientID)
	if err != nil {
		return nil, err
	}
	graph := map[string][]DirectoryEdge{}
	for rows.Next() {
		var name string
		var raw []byte
		if err = rows.Scan(&name, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		if !registry.HasTable(name) {
			continue
		}
		var edges []DirectoryEdge
		if json.Unmarshal(raw, &edges) != nil {
			rows.Close()
			return nil, Invalid("目录主从映射无效")
		}
		graph[name] = edges
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return ResolveDirectoryPathWithFields(registry.HasColumn, graph, root, target)
}

func ResolveDirectoryPath(graph map[string][]DirectoryEdge, root, target string) ([]DirectoryEdge, error) {
	return ResolveDirectoryPathWithFields(meta.HasColumn, graph, root, target)
}

// ResolveDirectoryPathWithFields also validates candidate definitions before publication.
func ResolveDirectoryPathWithFields(hasColumn func(string, string) bool, graph map[string][]DirectoryEdge, root, target string) ([]DirectoryEdge, error) {
	var found []DirectoryEdge
	var walk func(string, []DirectoryEdge, map[string]bool) error
	walk = func(table string, path []DirectoryEdge, seen map[string]bool) error {
		if len(path) > 12 || seen[table] {
			return Invalid("目录主从映射存在环或超过12层")
		}
		if table == target {
			if found != nil {
				return Invalid("目录主从映射不唯一")
			}
			found = append([]DirectoryEdge{}, path...)
			return nil
		}
		seen[table] = true
		defer delete(seen, table)
		for _, edge := range graph[table] {
			if !hasColumn(edge.Table, edge.Key) {
				return Invalid("目录主从外键未发布")
			}
			if err := walk(edge.Table, append(append([]DirectoryEdge{}, path...), edge), seen); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, nil, map[string]bool{}); err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, Invalid("范围目录与逻辑表之间没有已发布的关系")
	}
	return found, nil
}

const directoryGraphSQL = `select lower(t.name),coalesce((select jsonb_agg(jsonb_build_object('table',lower(c.name),
 'foreign_key',lower(coalesce((select dbname from xhsky_meta_runtime.sys_column where id=r.sys_refby_column_id),
 (select x.dbname from xhsky_meta_runtime.sys_column x where x.sys_table_id=c.id and x.ref_column_id=t.pk_column_id order by x.orderno,x.id limit 1))))
 order by r.orderno nulls last,r.id) from xhsky_meta_runtime.sys_refbytable r join xhsky_meta_runtime.sys_table c on c.id=r.sys_refby_table_id and c.isactive='Y'
 where r.sys_table_id=t.id and coalesce(r.sys_client_id,0) in (0,$1) and r.isactive='Y'),'[]') from xhsky_meta_runtime.sys_table t where t.isactive='Y'`
