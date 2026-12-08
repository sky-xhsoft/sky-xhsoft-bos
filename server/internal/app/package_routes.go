package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/security"
)

func (a *App) packageManifest(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	tx := a.db(ctx).(pgx.Tx)
	subject, err := security.LoadSubject(ctx, tx, current(r).ID)
	if err != nil {
		return err
	}
	command, _ := catalog.SystemCommandByName("RELOAD_SCHEMA")
	if err = catalog.AuthorizeSystemCommand(ctx, tx, subject, command); err != nil {
		return err
	}
	if subject.ClientID <= 0 {
		return fail(422, "示例包需要目标租户")
	}
	if r.Method == http.MethodGet {
		if r.URL.Query().Get("types") == "1" {
			types := map[string]any{}
			for name, k := range b.Kinds {
				types[name] = map[string]any{"phase": b.Phase(name), "columns": strings.Fields(k.Columns), "required": strings.Fields(k.Required), "links": k.Links, "capture": k.Table != ""}
			}
			write(w, 200, types)
			return nil
		}
		key := r.URL.Query().Get("key")
		if key == "" {
			rows, err := tx.Query(ctx, `select m.package_key,m.version,exists(select from xhsky_meta_runtime.sys_package_manifest p where p.id=m.id) from sys_package_manifest m where m.sys_client_id=$1 order by m.package_key,m.version desc`, subject.ClientID)
			if err != nil {
				return err
			}
			type summary struct {
				Key       string `json:"key"`
				Version   int    `json:"version"`
				Published bool   `json:"published"`
			}
			result, err := pgx.CollectRows(rows, pgx.RowToStructByPos[summary])
			if err != nil {
				return err
			}
			write(w, 200, result)
			return nil
		}
		version, err := strconv.Atoi(r.URL.Query().Get("version"))
		if err != nil {
			return fail(422, "版本无效")
		}
		table := "public.sys_package_manifest"
		if r.URL.Query().Get("published") == "1" {
			command, _ = catalog.SystemCommandByName("EXPORT_SCHEMA")
			if err = catalog.AuthorizeSystemCommand(ctx, tx, subject, command); err != nil {
				return err
			}
			table = "xhsky_meta_runtime.sys_package_manifest"
		}
		var doc json.RawMessage
		err = tx.QueryRow(ctx, "select manifest from "+table+" where sys_client_id=$1 and package_key=$2 and version=$3", subject.ClientID, key, version).Scan(&doc)
		if errors.Is(err, pgx.ErrNoRows) {
			return fail(404, "未找到对应版本的清单")
		}
		if err != nil {
			return err
		}
		if r.URL.Query().Get("download") == "1" {
			if table != "xhsky_meta_runtime.sys_package_manifest" {
				return fail(422, "只能分发已发布版本")
			}
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-v%d.json"`, key, version))
			var compact bytes.Buffer
			if err = json.Compact(&compact, doc); err != nil {
				return err
			}
			write(w, 200, b.Pack(compact.Bytes()))
		} else {
			write(w, 200, doc)
		}
		return nil
	}
	var in struct {
		Manifest b.Manifest       `json:"manifest"`
		Archive  *b.Archive       `json:"archive"`
		Bindings map[string]int64 `json:"bindings"`
		Sources  map[string]int64 `json:"sources"`
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return fail(415, "请使用 JSON 请求")
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&in); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		return fail(400, "清单 JSON 无效或超过 32 MiB")
	}
	if in.Archive != nil {
		if r.PathValue("operation") != "install" || in.Manifest.Key != "" || in.Manifest.Version != 0 || in.Manifest.Items != nil {
			return fail(422, "安装文件和编辑中的清单只能选一项")
		}
		in.Manifest, err = in.Archive.Open()
		if err != nil {
			return fail(422, err.Error())
		}
	} else if raw, err := json.Marshal(in.Manifest); err != nil || len(raw) > 12<<20 {
		return fail(422, "清单超过 12 MiB")
	}
	switch r.PathValue("operation") {
	case "capture":
		command, _ = catalog.SystemCommandByName("EXPORT_SCHEMA")
		if err = catalog.AuthorizeSystemCommand(ctx, tx, subject, command); err != nil {
			return err
		}
		if err = a.capturePackage(r, &in.Manifest, in.Sources, subject); err != nil {
			return err
		}
		write(w, 200, in.Manifest)
	case "save":
		if _, err = in.Manifest.Plan(); err != nil {
			return fail(422, err.Error())
		}
		var locked bool
		if err = tx.QueryRow(ctx, `select exists(select from xhsky_meta_runtime.sys_package_manifest where sys_client_id=$1 and package_key=$2 and version=$3)`, subject.ClientID, in.Manifest.Key, in.Manifest.Version).Scan(&locked); err != nil {
			return err
		}
		if locked {
			return fail(409, "已发布的包版本不可修改，请增加版本号")
		}
		_, err = tx.Exec(ctx, `insert into sys_package_manifest(sys_client_id,package_key,version,manifest) values($1,$2,$3,$4) on conflict(sys_client_id,package_key,version) do update set manifest=excluded.manifest`, subject.ClientID, in.Manifest.Key, in.Manifest.Version, in.Manifest)
		if err != nil {
			return err
		}
		write(w, 200, map[string]string{"message": "清单草稿已保存"})
	case "install":
		installer := packageInstall{ctx: ctx, tx: tx, subject: subject, manifest: in.Manifest, bindings: in.Bindings}
		installed, err := installer.install()
		if err != nil {
			return err
		}
		write(w, 200, map[string]bool{"installed": installed})
	default:
		return fail(404, "未知示例包操作")
	}
	return nil
}

// Capture explicitly selected published configuration records. Local source IDs
// are discarded. A missing selected dependency is a diagnostic, never a raw ID.
func (a *App) capturePackage(r *http.Request, m *b.Manifest, sources map[string]int64, s security.Subject) error {
	type target struct {
		kind string
		id   int64
	}
	if len(m.Items) == 0 || len(m.Items) > 4000 {
		return fail(422, "清单须包含 1 至 4000 个条目")
	}
	keys := map[target]string{}
	tx := a.db(r.Context())
	for _, it := range m.Items {
		if id, ok := sources[it.Key]; ok {
			if b.Kinds[it.Type].Table == "" || id <= 0 || keys[target{it.Type, id}] != "" {
				return fail(422, it.Key+"：来源必须是唯一的配置记录")
			}
			keys[target{it.Type, id}] = it.Key
		}
	}
	if len(keys) != len(sources) {
		return fail(422, "来源键不在清单内")
	}
	// Selected assets can be much larger than the HTTP request consisting of source IDs.
	var totalBytes int
	var baseItems []b.Item
	for i := range m.Items {
		it := &m.Items[i]
		id, ok := sources[it.Key]
		if !ok {
			continue
		}
		k := b.Kinds[it.Type]
		rel := "xhsky_meta_runtime." + meta.Quote(k.Table)

		var row map[string]json.RawMessage
		query := "select to_jsonb(t) from " + rel + " t where id=$1"
		args := []any{id}
		if k.Tenant {
			query += " and (sys_client_id=$2 or sys_client_id is null)"
			args = append(args, s.ClientID)
		}
		err := tx.QueryRow(r.Context(), query, args...).Scan(&row)
		if err == pgx.ErrNoRows {
			return fail(404, it.Key+"：未找到有权导出的已发布配置")
		}
		if err != nil {
			return err
		}
		authTable, authID := k.Table, id
		if it.Type == "notification-template" || it.Type == "notification-source" || it.Type == "form-profile" {
			authTable, authID = "sys_table", 10010
		} else if it.Type == "command-binding" {
			authTable, authID = "sys_directory", meta.CommandDirectory[packageText(row["command_key"])]
		} else if it.Type == "time-rule" || isRule(*it) || it.Type == "workflow-binding" || b.StateKind(it.Type) || it.Type == "ui-binding" || b.ReportBindingKind(it.Type) || it.Type == "reference-label" {
			authTable = "sys_table"
			authID, _ = strconv.ParseInt(packageText(row["sys_table_id"]), 10, 64)
		}
		if it.Type == "report-navigation" {
			authTable = "sys_directory"
			authID = number(packageText(row["catalog_id"]))
		}
		decision, err := a.decision(r, authTable, "Q", &authID)
		if err != nil {
			return err
		}
		if !decision.Allowed {
			return fail(403, decision.Reason)
		}
		// Rule records are authorized through their parent form. Ordinary catalog
		// records additionally respect per-field grade restrictions.
		readable := func(col string) bool {
			if it.Type == "notification-template" || it.Type == "notification-source" || it.Type == "form-profile" || it.Type == "ui-binding" || it.Type == "command-binding" || b.ReportBindingKind(it.Type) || it.Type == "reference-label" || it.Type == "time-rule" || isRule(*it) || it.Type == "workflow-binding" || b.StateKind(it.Type) {
				return true
			}
			cap, registered := decision.Fields[col]
			return !registered || cap.Allowed
		}
		if it.Type == "ui-binding" || it.Type == "time-rule" || b.StateKind(it.Type) {
			column := "props"
			if it.Type != "ui-binding" {
				column = "definition"
			}
			var props map[string]json.RawMessage
			if err = json.Unmarshal(row[column], &props); err != nil {
				return err
			}
			for key := range k.Links {
				if key != "sys_table_id" {
					row[key] = props[key]
					delete(props, key)
				}
			}
			row[column], err = json.Marshal(props)
			if err != nil {
				return err
			}
		}
		links := k.Links
		if it.Type == "workflow-binding" {
			var d meta.BindingDefinition
			if err = json.Unmarshal(row["definition"], &d); err != nil {
				return err
			}
			links = map[string]string{"sys_table_id": "form"}
			for i, program := range d.Programs {
				col := "program." + program.Key
				links[col] = "base-action"
				row[col], _ = json.Marshal(program.ActionID)
				d.Programs[i].ActionID = 0
			}
			row["definition"], err = json.Marshal(d)
			if err != nil {
				return err
			}
		}
		it.Values = map[string]string{}
		it.Refs = map[string]string{}
		for _, col := range strings.Fields(k.Columns) {
			if str := packageText(row[col]); str != "" {
				if !readable(col) {
					return fail(403, "无权导出配置字段："+col)
				}
				it.Values[col] = str
			}
		}
		for col, kind := range links {
			str := packageText(row[col])
			if str == "" || str == "0" {
				continue
			}
			if !readable(col) {
				return fail(403, "无权导出配置引用："+col)
			}
			id, err := strconv.ParseInt(str, 10, 64)
			if err != nil {
				return err
			}
			if it.Type == "sms-report-binding" {
				table := map[string]string{"form": "sys_table", "base-queue": "sys_processqueue", "base-sms-process": "sys_process"}[kind]
				if table != "" {
					if err = a.authorizeRecord(r, table, "Q", id); err != nil {
						return err
					}
				}
			}
			if kind == "base-action" {
				d, err := a.decision(r, "sys_action", "Q", &id)
				if err != nil {
					return err
				}
				if !d.Allowed || !d.Fields["name"].Allowed || !d.Fields["sys_table_id"].Allowed {
					return fail(403, "无权导出动作标识")
				}
			}
			key := keys[target{kind, id}]
			if key == "" {
				baseKind := "base-" + strings.TrimPrefix(kind, "base-")
				base, err := baseRecord(r.Context(), tx, baseKind, s.ClientID, id, nil)
				if err != nil {
					return fail(422, it.Key+"："+col+" 缺少已选依赖 "+kind+" #"+str)
				}
				// The key contains a digest of portable names, never the source database ID.
				canonical, _ := json.Marshal(base.previous)
				key = baseKind + "." + b.Digest(canonical)[:24]
				found := false
				for _, existing := range m.Items {
					if existing.Key == key {
						found = true
						break
					}
				}
				if !found {
					baseItems = append(baseItems, b.Item{Key: key, Type: baseKind, Phase: "define", Policy: "fail", Source: m.Version, Values: base.previous})
				}
				keys[target{kind, id}] = key
			}
			it.Refs[col] = key
		}
		if it.Type == "report" || it.Type == "print" {
			source := packagePrintSource(it.Type)
			it.File = nil
			if err = a.printSourcePermission(r, source, id, "Q"); err != nil {
				return err
			}
			var f b.File
			err = tx.QueryRow(r.Context(), "select filename,content from xhsky_meta_runtime."+source.files+" where "+source.key+"=$1", id).Scan(&f.Name, &f.Content)
			if err == nil {
				f.Content, err = b.MapSubreports(f.Content, func(ref string) (string, error) {
					str, ok := strings.CutPrefix(ref, "t")
					id, parseErr := strconv.ParseInt(str, 10, 64)
					if !ok || parseErr != nil || keys[target{"report", id}] == "" {
						return "", fmt.Errorf("缺少已选子模板 %s", ref)
					}
					return "key:" + keys[target{"report", id}], nil
				})
				if err != nil {
					return fail(422, err.Error())
				}
				f.SHA256 = b.Digest(f.Content)
				it.File = &f
			} else if err != pgx.ErrNoRows {
				return err
			}
		}
		raw, err := json.Marshal(it)
		if err != nil {
			return err
		}
		totalBytes += len(raw)
		if totalBytes > 12<<20 {
			return fail(422, "采集的清单超过 12 MiB")
		}
	}
	m.Items = append(m.Items, baseItems...)
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(raw) > 12<<20 {
		return fail(422, "采集的清单超过 12 MiB")
	}
	if _, err := m.Plan(); err != nil {
		return fail(422, err.Error())
	}
	return nil
}
