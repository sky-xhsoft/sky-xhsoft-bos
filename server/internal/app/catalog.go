package app

import (
	"errors"
	"net/http"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/security"
)

func (a *App) registerCatalog() {
	a.route("GET /api/forms/{id}/data-source", true, a.formSourceSettings)
	a.route("PUT /api/forms/{id}/data-source", true, a.formSourceSettings)
	a.route("GET /api/forms/{id}/reference-labels", true, a.referenceLabelSettings)
	a.route("PUT /api/forms/{id}/reference-labels", true, a.referenceLabelSettings)
	a.route("GET /api/fields/{id}/reference-source", true, a.referenceSourceSettings)
	a.route("PUT /api/fields/{id}/reference-source", true, a.referenceSourceSettings)
	for _, method := range []string{"GET", "PUT", "PATCH"} {
		a.route(method+" /api/forms/{id}/print-bindings", true, a.formPrintBindings)
	}
	a.route("GET /api/forms/{id}/sms-report-binding", true, a.formSMSBinding)
	a.route("PUT /api/forms/{id}/sms-report-binding", true, a.formSMSBinding)
	a.route("GET /api/forms/{id}/ui-bindings", true, a.formUIBindings)
	a.route("PUT /api/forms/{id}/ui-bindings", true, a.formUIBindings)
	a.route("GET /api/b/command-bindings", true, a.commandBindings)
	a.route("PUT /api/b/command-bindings", true, a.commandBindings)
	a.route("GET /api/forms/{id}/system-capabilities", true, a.formSettings)
	a.route("PUT /api/forms/{id}/system-capabilities", true, a.formSettings)
	a.route("GET /api/b/packages", true, a.packageManifest)
	a.route("POST /api/b/packages/{operation}", true, a.packageManifest)
	a.route("GET /api/b/commands/{command}", true, a.systemCommand)
	a.route("POST /api/b/commands/{command}", true, a.systemCommand)
	a.route("GET /api/b/commands/{command}/audit", true, a.systemCommandAudit)
	a.route("GET /api/b/layouts/{table}", true, a.catalogLayoutBinding)
	a.route("PUT /api/b/layouts/{table}", true, a.catalogLayoutBinding)
	a.route("GET /api/b/navigation", true, a.catalogNavigation)
	a.route("GET /api/b/{table}/{id}/membership-choices", true, a.catalogMembershipChoices)
	(catalog.HTTP{
		Autonomous:    a.DB,
		ManagedRunner: a.runManagedAction,
		DB:            func(r *http.Request) security.DB { return a.db(r.Context()) },
		Actor:         func(r *http.Request) int64 { return current(r).ID },
	}).
		Register(func(pattern string, handler catalog.Handler) { a.route(pattern, true, handler) })
	a.route("GET /api/b/catalog/{table}", true, func(w http.ResponseWriter, r *http.Request) error {
		entry, ok := catalog.Lookup(r.PathValue("table"))
		if !ok {
			return fail(404, "未登记的 B 线入口")
		}
		if _, err := a.load(r, "Q"); err != nil {
			return err
		}
		result := map[string]any{"entry": entry}
		if entry.Table == "sys_syscommand" {
			ctx := r.Context()
			db := a.db(ctx)
			subject, err := security.LoadSubject(ctx, db, current(r).ID)
			if err != nil {
				return err
			}
			type entry struct {
				catalog.SystemCommand
				Last *commandAudit `json:"last,omitempty"`
			}
			commands := []entry{}
			registered, err := catalog.PublishedCommands(ctx, db)
			if err != nil {
				return err
			}
			for _, command := range registered {
				if err = catalog.AuthorizeSystemCommand(ctx, db, subject, command); err != nil {
					var denied *security.Error
					if errors.As(err, &denied) && denied.Status == http.StatusForbidden {
						continue
					}
					return err
				}
				item := entry{SystemCommand: command}
				last, err := commandHistory(ctx, db, subject.ClientID, command.ID, 1)
				if err != nil {
					return err
				}
				if len(last) != 0 {
					item.Last = &last[0]
				}
				commands = append(commands, item)
			}
			result["commands"] = commands
			result["manage_bindings"] = security.Capability(ctx, db, subject, "metadata.publish") == nil
		}
		write(w, 200, result)
		return nil
	})
}

func catalogOperation(table, action string) error {
	if !catalog.CanOperate(table, action) {
		return fail(403, "此入口当前仅开放查询，维护与专用操作将在后续批次开放")
	}
	return nil
}

func applyCatalog(m *Model) {
	fields := m.Fields[:0]
	for _, field := range m.Fields {
		if !catalog.CredentialField(m.Name, field.Original) && !catalog.CredentialField(m.Name, field.Key) {
			fields = append(fields, field)
		}
	}
	m.Fields = fields
}
