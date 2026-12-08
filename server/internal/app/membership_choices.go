package app

import (
	"net/http"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// Membership maintenance has no source reference field. Its candidates are draft
// records, filtered by the same published field and row permissions as references.
func (a *App) catalogMembershipChoices(w http.ResponseWriter, r *http.Request) error {
	table := r.PathValue("table")
	if table != "sys_users" && table != "sys_groups" {
		return fail(404, "对象不支持成员管理")
	}
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	if err = security.Capability(r.Context(), a.db(r.Context()), security.Subject{UserID: current(r).ID}, "user.manageMembership"); err != nil {
		return err
	}
	r = r.WithContext(meta.WithDraftData(r.Context()))
	if err = a.authorizeRecord(r, table, "M", id); err != nil {
		return err
	}
	target := "sys_groups"
	if table == "sys_groups" {
		target = "sys_users"
	}
	choices, err := a.publishedReferences(r, target, "", "", 1000, nil, nil, nil)
	if err != nil {
		return err
	}
	write(w, 200, choices)
	return nil
}
