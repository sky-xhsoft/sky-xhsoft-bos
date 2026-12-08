package app

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

type portalComponent struct {
	Key   string `json:"key"`
	Width int    `json:"width"`
	// Height is the block's height preset (X3); layouts without blocks omit it.
	Height  string `json:"height,omitempty"`
	Visible bool   `json:"visible"`
}

var portalKey = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

func validatePortalLayout(items []portalComponent) error {
	if items == nil || len(items) > 100 {
		return fail(422, "门户布局无效")
	}
	seen := map[string]bool{}
	for _, item := range items {
		if !portalKey.MatchString(item.Key) || seen[item.Key] || item.Width < 1 || item.Width > 12 {
			return fail(422, "组件键重复、无效或宽度超出 1 至 12 栏")
		}
		if item.Height != "" && !slices.Contains(meta.PortalHeights, item.Height) {
			return fail(422, "区块高度须为预设值")
		}
		seen[item.Key] = true
	}
	return nil
}

// validatePortalBlockLayout checks a saved layout against the published blocks
// of a portal: every key is an enabled block and each chosen size is one the
// block offers. A portal without blocks (the original single-list portal) keeps
// the generic rule above.
func validatePortalBlockLayout(blocks map[string]meta.PortalSizes, items []portalComponent) error {
	if len(blocks) == 0 {
		return nil
	}
	for _, item := range items {
		sizes, ok := blocks[item.Key]
		if !ok || !slices.Contains(sizes.Widths, item.Width) ||
			(item.Height != "" && !slices.Contains(sizes.Heights, item.Height)) {
			return fail(422, "门户布局包含未知区块或超出区块可选尺寸："+item.Key)
		}
	}
	return nil
}

// portalBlockCount reports how many enabled blocks a published portal has.
func (a *App) portalBlockCount(r *http.Request, portal int64) (int, error) {
	var count int
	err := a.db(r.Context()).QueryRow(r.Context(), `select count(*) from xhsky_meta_runtime.sys_portal_block
where portal_id=$1 and isactive='Y'`, portal).Scan(&count)
	return count, err
}

// portalBlockSizes reads the offered sizes of a portal's enabled blocks.
func (a *App) portalBlockSizes(ctx context.Context, portal int64) (map[string]meta.PortalSizes, error) {
	rows, err := a.db(ctx).Query(ctx, `select block_key,allowed_sizes from xhsky_meta_runtime.sys_portal_block
where portal_id=$1 and isactive='Y'`, portal)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sizes := map[string]meta.PortalSizes{}
	for rows.Next() {
		var key string
		var raw []byte
		if err = rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		var offered meta.PortalSizes
		if err = json.Unmarshal(raw, &offered); err != nil {
			return nil, err
		}
		sizes[key] = offered
	}
	return sizes, rows.Err()
}

type portalRole struct {
	ID         int64           `json:"id"`
	Name       string          `json:"name"`
	Member     bool            `json:"member"`
	Components json.RawMessage `json:"components,omitempty"`
}

func (a *App) portalLayout(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	r.SetPathValue("table", "sys_portal")
	model, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	if model.formRole != "layout.portal" {
		return fail(403, "缺少门户布局角色")
	}
	if err = a.authorizeRecord(r, "sys_portal", "Q", id); err != nil {
		return err
	}
	ctx := r.Context()
	db := a.db(ctx)
	actor := current(r).ID
	var active bool
	if err = db.QueryRow(ctx, "select exists(select from xhsky_meta_runtime.sys_portal where id=$1 and isactive='Y')", id).Scan(&active); err != nil {
		return err
	}
	if !active {
		return fail(404, "门户尚未发布或已停用")
	}
	edit, err := a.decision(r, "sys_portal", "M", &id)
	if err != nil {
		return err
	}
	manageRoles := edit.Allowed && strings.Contains(model.Mask, "M")
	rows, err := db.Query(ctx, `select g.id,g.name,gu.user_id is not null,l.components from xhsky_user u
		join xhsky_group g on g.sys_client_id=u.sys_client_id and g.isactive
		left join xhsky_group_user gu on gu.group_id=g.id and gu.user_id=u.id
		left join sys_portal_layout l on l.portal_id=$2 and l.group_id=g.id
		where u.id=$1 and ($3 or gu.user_id is not null) order by g.id`, actor, id, manageRoles)
	if err != nil {
		return err
	}
	roles, err := pgx.CollectRows(rows, pgx.RowToStructByPos[portalRole])
	if err != nil {
		return err
	}
	column, owner := "user_id", actor
	if raw := r.URL.Query().Get("group"); raw != "" {
		group, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || group <= 0 {
			return fail(400, "角色无效")
		}
		if !manageRoles {
			return fail(403, "没有维护角色布局的权限")
		}
		exists := false
		for _, role := range roles {
			if role.ID == group {
				exists = true
				break
			}
		}
		if !exists {
			return fail(404, "角色不可用")
		}
		column, owner = "group_id", group
	}
	if r.Method == http.MethodGet {
		var personal json.RawMessage
		err = db.QueryRow(ctx, "select components from sys_portal_layout where portal_id=$1 and user_id=$2", id, actor).Scan(&personal)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		write(w, 200, map[string]any{"personal": personal, "roles": roles, "manage_roles": manageRoles})
		return nil
	}
	var input struct {
		Components []portalComponent `json:"components"`
		Previous   json.RawMessage   `json:"previous"`
	}
	if err = decode(w, r, &input); err != nil {
		return err
	}
	if len(input.Previous) == 0 {
		return fail(422, "缺少原布局")
	}
	// Write requests hold the policy write lock until commit. Compare only the scope
	// being edited so independent personal and role changes do not conflict.
	var matches bool
	err = db.QueryRow(ctx, "select coalesce((select components from sys_portal_layout where portal_id=$1 and "+column+"=$2),'null'::jsonb)=$3::jsonb", id, owner, input.Previous).Scan(&matches)
	if err != nil {
		return err
	}
	if !matches {
		return fail(409, "布局已被修改，请关闭设置并刷新后重试")
	}
	switch r.Method {
	case "PUT":
		if err = validatePortalLayout(input.Components); err != nil {
			return err
		}
		sizes, err := a.portalBlockSizes(ctx, id)
		if err != nil {
			return err
		}
		if err = validatePortalBlockLayout(sizes, input.Components); err != nil {
			return err
		}
		_, err = db.Exec(ctx, "insert into sys_portal_layout(portal_id,"+column+",components) values($1,$2,$3) on conflict(portal_id,"+column+") do update set components=excluded.components", id, owner, input.Components)
		if err != nil {
			return err
		}
		write(w, 200, map[string]bool{"saved": true})
	case "DELETE":
		_, err = db.Exec(ctx, "delete from sys_portal_layout where portal_id=$1 and "+column+"=$2", id, owner)
		if err != nil {
			return err
		}
		write(w, 200, map[string]bool{"removed": true})
	}
	return nil
}
