package app

import (
	"io"
	"net/http"
	"os"
	"time"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/portal"
	"xh-sky/server/internal/security"
)

func (a *App) registerPortal() {
	a.route("GET /api/f/certificate", true, a.portalCertificate)
}

func (a *App) portalCertificate(w http.ResponseWriter, r *http.Request) error {
	// Source action2077 required AD_V_PARAM_LIST.WRITE, not permission to edit the action definition.
	if err := a.allow(r, "sys_v_param", "M"); err != nil {
		return err
	}
	// The entry is any enabled accordion action of SYS_V_PARAM whose handler is
	// go:f.certificate, the handler registered for the certificate.view effect;
	// the available-action check below limits it to SYS_V_PARAM.
	rows, err := a.db(r.Context()).Query(r.Context(), `select id from xhsky_meta_runtime.sys_action
 where isactive='Y' and displaytype='accord' and actiontype<>'ui'
 and coalesce(nullif(content,''),scripts)='go:f.certificate'`)
	if err != nil {
		return err
	}
	entries := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		entries[id] = true
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	if len(entries) == 0 {
		return fail(403, "客户证书动作未启用")
	}
	actions, err := catalog.AvailableActions(r.Context(), a.db(r.Context()), current(r).ID, "sys_v_param")
	if err != nil {
		return err
	}
	allowed := false
	for _, action := range actions {
		scope, e := security.ParseScope(action.Filter)
		if entries[action.ID] && action.UIEffect == portal.CertificateEffect && action.Enabled && e == nil && scope.Kind == "true" {
			allowed = true
		}
	}
	if !allowed {
		return fail(403, "客户证书动作当前不可用")
	}
	var raw []byte
	if path := os.Getenv("XHSKY_CUSTOMER_CERT_FILE"); path != "" {
		file, err := os.Open(path)
		if err != nil {
			return fail(422, "无法读取本地公钥证书")
		}
		defer file.Close()
		raw, err = io.ReadAll(io.LimitReader(file, (1<<20)+1))
		if err != nil {
			return fail(422, "无法读取本地公钥证书")
		}
	}
	write(w, 200, portal.InspectCertificate(raw, time.Now()))
	return nil
}
