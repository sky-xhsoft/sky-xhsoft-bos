package app

import (
	"errors"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

type schemaTable struct {
	Name    string   `json:"name"`
	Fields  []Field  `json:"fields"`
	Layouts []Layout `json:"layouts"`
}
type schemaSnapshot struct {
	Format string        `json:"format"`
	Tables []schemaTable `json:"tables"`
}

func (a *App) schemaSnapshot(r *http.Request, scope string) (schemaSnapshot, error) {
	out := schemaSnapshot{Format: "xhsky-published-layout-v1", Tables: []schemaTable{}}
	names := []string{}
	for _, name := range meta.Tables() {
		if scope == "" || name == scope {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		var enabled bool
		if err := a.db(r.Context()).QueryRow(r.Context(), `select exists(select 1 from xhsky_meta_runtime.sys_table t
 join xhsky_meta_runtime.sys_tablecategory c on c.id=t.sys_tablecategory_id join xhsky_meta_runtime.sys_subsystem s on s.id=c.sys_subsystem_id
 where lower(t.name)=$1 and t.isactive='Y' and c.isactive='Y' and s.isactive='Y')`, name).Scan(&enabled); err != nil {
			return out, err
		}
		if !enabled {
			continue
		}
		m, err := a.model(r.Context(), name)
		if err != nil {
			return out, err
		}
		d, err := a.decision(r, name, "Q", nil)
		if err != nil {
			return out, err
		}
		if !d.Allowed {
			continue
		}
		if err = a.secureModel(r, m); err != nil {
			return out, err
		}
		out.Tables = append(out.Tables, schemaTable{Name: name, Fields: m.Fields, Layouts: m.Layouts})
	}
	if scope != "" && len(out.Tables) == 0 {
		return out, fail(404, "没有可导出的匹配表")
	}
	return out, nil
}

type commandInput struct {
	Confirmed bool   `json:"confirmed"`
	UserID    int64  `json:"user_id"`
	Query     string `json:"query"`
	Page      int    `json:"page"`
}

func (a *App) systemCommand(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	db := a.db(ctx)
	command, ok := catalog.SystemCommandByName(r.PathValue("command"))
	if !ok {
		return security.Missing("未注册的系统命令")
	}
	subject, err := security.LoadSubject(ctx, db, current(r).ID)
	if err != nil {
		return err
	}
	if r.Method == http.MethodGet && command.Name == "RELOAD_SCHEMA" {
		if err = catalog.AuthorizeSystemCommand(ctx, db, subject, command); err != nil {
			return err
		}
		status, err := published.Inspect(ctx, db)
		if err != nil {
			return err
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		status.Paginate(page)
		if r.URL.Query().Get("summary") == "1" {
			status.Changes = []published.Change{}
		} else if status.History, err = published.History(ctx, db); err != nil {
			return err
		}
		write(w, 200, status)
		return nil
	}
	return a.runAuditedCommand(w, r, command, subject, func(w http.ResponseWriter, r *http.Request, parameters map[string]any) error {
		db := a.db(r.Context())
		if err := catalog.AuthorizeSystemCommand(r.Context(), db, subject, command); err != nil {
			return err
		}
		var input commandInput
		if r.Method == http.MethodPost {
			if err := decode(w, r, &input); err != nil {
				return err
			}
		} else if command.Name != "EXPORT_SCHEMA" {
			return fail(405, "此系统命令需要POST请求")
		}
		switch command.Name {
		case "EXPORT_SCHEMA":
			scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("table")))
			snapshot, err := a.schemaSnapshot(r, scope)
			if err != nil {
				return err
			}
			parameters["tables"] = len(snapshot.Tables)
			if scope != "" {
				parameters["table"] = scope
			}
			w.Header().Set("Content-Disposition", `attachment; filename="xhsky-published-metadata.json"`)
			write(w, 200, snapshot)
		case "RELOAD_SCHEMA":
			if !input.Confirmed {
				return fail(422, "请确认重新装载系统结构")
			}
			actor := current(r)
			version, err := published.Publish(r.Context(), db, &actor.ID, actor.Name)
			if err != nil {
				var validation *published.ValidationError
				if errors.As(err, &validation) {
					parameters["issues"] = len(validation.Issues)
					parameters["validation_errors"] = validation.Issues
					return validation
				}
				log.Printf("metadata publication failed: %v", err)
				return fail(500, "重新装载失败，已发布版本保持不变")
			}
			parameters["version"] = version.Version
			write(w, 200, map[string]any{"message": "校验通过，已重新装载系统结构", "current": version})
		case catalog.SessionCommand:
			return a.onlineUsers(w, r, subject, input, parameters)
		case "WIKI":
			write(w, 200, systemHelp)
		default:
			return fail(422, "系统命令未注册处理器")
		}
		return nil
	})
}
