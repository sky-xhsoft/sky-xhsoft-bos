package app

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type Field struct {
	ProfileChoices    *[]profileChoice `json:"profile_choices,omitempty"`
	ActionID          int64            `json:"action_id,omitempty"`
	DisplayRows       int              `json:"display_rows"`
	DisplayCols       int              `json:"display_cols"`
	DisplayWidth      int              `json:"display_width"`
	Comments          string           `json:"comments"`
	ShowComments      bool             `json:"show_comments"`
	Multiple          bool             `json:"multiple,omitempty"`
	DisplayType       string           `json:"display_type,omitempty"`
	Link              bool             `json:"link,omitempty"`
	referenceSource   string
	referenceTargetID int64
	referenceParentID int64
	ReferenceFilter   string   `json:"-"`
	SourceTable       string   `json:"source_table,omitempty"`
	ReferenceParents  []string `json:"reference_parents,omitempty"`
	ReferenceParent   string   `json:"reference_parent,omitempty"`
	ReferenceName     string   `json:"reference_name,omitempty"`
	ID                int64    `json:"id"`
	Key               string   `json:"key"`
	Original          string   `json:"original"`
	Label             string   `json:"label"`
	Type              string   `json:"type"`
	ColType           string   `json:"coltype,omitempty"` // SYS_COLUMN.COLTYPE preserves NUMBER(p,s) for totals.
	DateTime          bool     `json:"datetime,omitempty"`
	Mask              string   `json:"mask"`
	Required          bool     `json:"required"`
	Modifiable        bool     `json:"modifiable"`
	obtainOnModify    bool     // Original modify MASK, before server-owned inputs are disabled.
	Obtain            string   `json:"obtain"`
	Default           any      `json:"default"`
	Reference         int64    `json:"reference,omitempty"`
	OptionGroup       int64    `json:"option_group,omitempty"`
	MaxLength         int      `json:"max_length,omitempty"`
	Regex             string   `json:"regex,omitempty"`
	configurationOrg  bool
	Physical          bool   `json:"physical"`
	Expr              string `json:"-"`
	// Original ISUPPERCASE: query input is upper-cased (nds.query.Expression).
	Uppercase bool `json:"uppercase,omitempty"`
	// SYS_COLUMN.SEQUENCENAME: the SYS_SEQUENCE a sheetNo field takes its number from.
	Sequence string `json:"-"`
	// SYS_COLUMN.SUMMETHOD: "sum" shows page and full totals under the list (SumMethodFactory).
	SumMethod string `json:"summethod,omitempty"`
	// SYS_COLUMN.ISINDEXED / ORDERNO: the generated standard view (第3项) uses them.
	Indexed bool  `json:"-"`
	OrderNo int64 `json:"-"`
	// Referenced table's AK, used when the user types text into a reference
	// condition (QueryUtils.parseConditionInColumnLinkForUI appends the AK column).
	RefTable   string `json:"-"`
	RefAKExpr  string `json:"-"`
	RefAKType  string `json:"-"`
	RefAKUpper bool   `json:"-"`
	// SYS_COLUMN.ERRMSG: the message when REGEXPRESSION fails (ColumnCheckImpl).
	ErrMsg string `json:"errmsg,omitempty"`
	// SYS_COLUMN.STATSIZE: characters of the column in list editing / printing (平均长度).
	StatSize int `json:"statsize,omitempty"`
	// SYS_COLUMN.PROPS ispassword: shown masked (r6_props.go).
	Password bool `json:"password,omitempty"`
	// Referenced table PROPS embed_obj_hide: hidden while editing in an embedded list.
	EmbedHide bool `json:"embed_hide,omitempty"`
	// SYS_COLUMN.PROPS copy_reset: copies reset the field to its default.
	copyReset bool
	// PROPS fast_save_dv (defaults for a fast-saved referenced record) and reflable.
	fastSaveDV       map[string]any
	refLabel         [2]int64
	refLabelResolved bool
	// Referenced table SYS_TABLE.ISDROPDOWN=Y: the lookup is a dropdown table (DropdownQuery).
	ReferenceDropdown bool `json:"reference_dropdown,omitempty"`
	// SYS_COLUMN.DISPLAY_PROPS / VISIBLE_WHEN / CLEAR_WHEN_HIDDEN (field_display.go).
	DisplayProps    map[string]any   `json:"display_props,omitempty"`
	VisibleWhen     []FieldCondition `json:"visible_when,omitempty"`
	ClearWhenHidden bool             `json:"clear_when_hidden,omitempty"`
}
type Selection struct {
	C   string `json:"c"`
	D   string `json:"d"`
	Key string `json:"key"`
}
type Layout struct {
	Shared     bool           `json:"shared,omitempty"`
	Revision   string         `json:"revision,omitempty"`
	Defaults   map[string]any `json:"defaults,omitempty"`
	ID         int64          `json:"id"`
	Name       string         `json:"name"`
	Conditions []Selection    `json:"conditions"`
	Selections []Selection    `json:"selections"`
	Orders     []struct {
		C string `json:"c"`
		T bool   `json:"t"`
	} `json:"orders"`
}
type Tab struct {
	RelationID        int64  `json:"relation_id,omitempty"`
	Component         string `json:"component,omitempty"`
	IsBundledWhenCopy bool   `json:"is_bundled_when_copy"`
	Table             string `json:"table"`
	Label             string `json:"label"`
	ForeignKey        string `json:"foreign_key"`
	// SYS_REFBYTABLE: FILTER decides whether the tab shows for a master record;
	// DISPLAYMODE controls placement; INLINEMODE and the child menu flag control editing.
	Filter       string `json:"filter,omitempty"`
	Assoc        string `json:"assoc,omitempty"`
	Inline       string `json:"inline,omitempty"`
	DisplayMode  string `json:"display_mode"`
	IsMenuObject bool   `json:"is_menu_object"`
}
type Model struct {
	SourceOptions       map[string][]favoriteOption `json:"source_options,omitempty"`
	SourceKey           string                      `json:"source_key,omitempty"`
	ReportRole          string                      `json:"report_role,omitempty"`
	lockStorage         string
	formRole            string
	SubmitCapability    string `json:"submit_capability,omitempty"`
	referenceLabels     []string
	StateField          string            `json:"state_field,omitempty"`
	WorkflowRoles       map[string]string `json:"workflow_roles,omitempty"`
	MatchEnabled        bool              `json:"match_enabled,omitempty"`
	MergeEnabled        bool              `json:"merge_enabled,omitempty"`
	Configuration       bool              `json:"configuration,omitempty"`
	ListPrint           bool              `json:"list_print,omitempty"`
	listPrintConfigured bool
	OptionStyles        map[int64][]OptionStyle `json:"option_styles,omitempty"`
	ShowLegends         string                  `json:"show_legends,omitempty"`

	RealTable      string              `json:"real_table,omitempty"`
	Tree           *TreeConfig         `json:"tree,omitempty"`
	Path           string              `json:"path,omitempty"`
	Extensions     map[string][]string `json:"extensions,omitempty"`
	DownloadSource map[string]string   `json:"download_source,omitempty"`
	UI             map[string]any      `json:"ui"`
	Display        Display             `json:"display"`
	DefaultSource  string              `json:"default_source"`
	Args           []any               `json:"-"`
	PolicyVersion  int64               `json:"policy_version"`
	EmbeddedEdit   *bool               `json:"embedded_edit,omitempty"`
	AK             string              `json:"ak,omitempty"`
	DK             string              `json:"dk,omitempty"`
	DefaultLayout  int64               `json:"default_layout"`
	ID             int64               `json:"id"`
	Name           string              `json:"name"`
	Label          string              `json:"label"`
	Mask           string              `json:"mask"`
	Fields         []Field             `json:"fields"`
	Layouts        []Layout            `json:"layouts"`

	// Table configuration before the executable Mask is pruned by user permissions.
	ConfiguredMask string `json:"configured_mask,omitempty"`
	// SYS_TABLE.PROPS (r6_props.go): isFold folds the object page's groups; orderby / ak2
	// shape the standard view.
	Fold       bool          `json:"fold,omitempty"`
	propsOrder []layoutOrder `json:"-"`
	ak2        string
	// PROPS list_defaults: initial conditions every layout and personal view inherits.
	listDefaults map[string]any
	// PROPS before_submit / check_submit / printcnt_column (r6_props.go).
	beforeSubmit, checkSubmit, printCountColumn string
	// PROPS fast_save / embed_obj_hide of this table (r6_props.go).
	fastSave, embedObjHide bool
	// SYS_TABLE.URL: a custom page url (page key and parameters) or a link for an existing record.
	PageTarget *navigationTarget `json:"page_target,omitempty"`
	Page       string            `json:"page,omitempty"`
	RowURL     string            `json:"row_url,omitempty"`
	RowTarget  string            `json:"row_target,omitempty"`
	// 短信报表 available: ISSMS on the table and the user (R4 T11).
	SMSReport       bool  `json:"sms_report,omitempty"`
	InitializeEmpty bool  `json:"initialize_empty,omitempty"`
	Tabs            []Tab `json:"tabs"`
}

func (m *Model) field(key string) *Field {
	for i := range m.Fields {
		if m.Fields[i].Key == key {
			return &m.Fields[i]
		}
	}
	return nil
}

func str(v any) string {
	if v == nil {
		return ""
	}
	if n, ok := v.(float64); ok {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func number(v any) int64 {
	switch v := v.(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	case json.Number:
		n, _ := v.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	}
	return 0
}

func bit(mask string, n int) bool { return len(mask) == 10 && mask[n] == '1' }

var lengthRE = regexp.MustCompile(`\((\d+)\)`)

func (a *App) model(ctx context.Context, name string) (*Model, error) {
	registry, err := meta.TransactionRegistry(ctx, a.db(ctx))
	if err != nil {
		return nil, err
	}
	expectedSource := meta.FavoriteSource(name)
	if expectedSource == "" && !registry.HasTable(name) {
		return nil, fail(404, "未发布的逻辑表")
	}
	m := &Model{Name: name, RealTable: registry.RealTable(name), Configuration: meta.IsConfiguration(name)}
	if e := a.db(ctx).QueryRow(ctx, `select case when exists(select from xhsky_state.binding where form_name=$2)
        or exists(select from xhsky_state.lock_rule where form_name=$2 or child=$2) then $2 else '' end,
        public.xhsky_form_role(lower(t.name)),public.xhsky_submit_capability(lower(t.name)), exists(select from xhsky_meta_runtime.sys_match_rule where sys_table_id=t.id), exists(select from xhsky_meta_runtime.sys_merge_rule where sys_table_id=t.id), concat_ws(' / ',s.name,c.name) from xhsky_meta_runtime.sys_table t
     left join xhsky_meta_runtime.sys_tablecategory c on c.id=t.sys_tablecategory_id left join xhsky_meta_runtime.sys_subsystem s on s.id=c.sys_subsystem_id
     where lower(t.name)=$1`, name, registry.Storage(name)).Scan(&m.lockStorage, &m.formRole, &m.SubmitCapability, &m.MatchEnabled, &m.MergeEnabled, &m.Path); e != nil {
		return nil, e
	}
	switch m.formRole {
	case "report.definition", "report.query", "print.report":
		m.ReportRole = m.formRole
	}

	var layouts, tabs []byte
	var filter string
	var rowURL, boundPage, props string
	actor, _ := ctx.Value(userKey).(identity)
	e := a.db(ctx).QueryRow(ctx, tableModelSQL, name, actor.ID).Scan(&m.ID, &m.Label, &m.Mask, &layouts, &tabs, &filter,
		&m.AK, &m.DK, &rowURL, &boundPage, &props, &m.ShowLegends, &m.listPrintConfigured, &m.referenceLabels, &m.SourceKey)
	if e != nil {
		return nil, fail(404, "表未启用或上级已停用")
	}
	if m.SourceKey != expectedSource {
		return nil, fail(404, "虚拟来源未发布")
	}
	m.ConfiguredMask = m.Mask // Configuration before authorization prunes the executable mask.
	// A custom page url (ns:name?k=v) is sent as written; the client resolves
	// the page key against its bundled components (I1).
	if _, ok, err := meta.ParseNavURL(rowURL); ok && err == nil {
		m.Page = strings.TrimSpace(rowURL)
	}
	// The bundled portal and system-command pages are bound to their form's page
	// slot (1037; 1045 cleared the portal form's url for it). The binding still
	// opens the page when the url names no navigation target (I4a).
	if m.Page == "" && boundPage != "" {
		m.Page = boundPage
	}
	if m.Page == "" {
		m.RowURL, m.RowTarget = splitRowURL(rowURL)
	}
	m.applyTableProps(props)
	if _, err := security.ParseTableScope(name, filter); err != nil {
		return nil, fail(422, "此表配置了尚未迁移的SQL过滤器，请先发布安全规则")
	}
	if e = json.Unmarshal(layouts, &m.Layouts); e != nil {
		return nil, e
	}
	// Bind the revision to the exact snapshot before keys and visible fields are normalized.
	for i := range m.Layouts {
		m.Layouts[i].Revision = viewRevision(m.Layouts[i])
	}
	if e = json.Unmarshal(tabs, &m.Tabs); e != nil {
		return nil, e
	}
	// Resolve reference ownership before opening the field cursor. Never acquire a
	// second pool connection while holding a cursor: parallel metadata requests
	// must work even when the pool is small.
	referenceTables := map[int64]int64{}
	rr, e := a.db(ctx).Query(ctx, "select id,sys_table_id::bigint from xhsky_meta_runtime.sys_column")
	if e != nil {
		return nil, e
	}
	for rr.Next() {
		var id, tableID int64
		if e = rr.Scan(&id, &tableID); e != nil {
			rr.Close()
			return nil, e
		}
		referenceTables[id] = tableID
	}
	e = rr.Err()
	rr.Close()
	if e != nil {
		return nil, e
	}
	type akInfo struct {
		key, coltype string
		upper        bool
		dropdown     bool
	}
	tableAKs := map[int64]akInfo{}
	ar, e := a.db(ctx).Query(ctx, `select t.id, coalesce(lower(c.dbname),''), coalesce(c.coltype,''),
 coalesce(c.isuppercase,'N')='Y', coalesce(t.isdropdown,'N')='Y'
 from xhsky_meta_runtime.sys_table t left join xhsky_meta_runtime.sys_column c on c.id=t.ak_column_id`)
	if e != nil {
		return nil, e
	}
	for ar.Next() {
		var id int64
		var info akInfo
		if e = ar.Scan(&id, &info.key, &info.coltype, &info.upper, &info.dropdown); e != nil {
			ar.Close()
			return nil, e
		}
		tableAKs[id] = info
	}
	e = ar.Err()
	ar.Close()
	if e != nil {
		return nil, e
	}
	rows, e := a.db(ctx).Query(ctx, columnModelSQL, m.ID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var f Field
		var ct, nullable, mod string
		var src []byte
		var refcol int64
		var columnProps, displayProps, visibleWhen string
		if e = rows.Scan(&f.ID, &f.Original, &f.Label, &ct, &f.Mask, &nullable, &mod, &f.Obtain, &f.Default,
			&f.OptionGroup, &f.Regex, &src, &refcol, &f.ReferenceFilter, &f.DisplayType, &f.Uppercase, &f.Sequence, &f.SumMethod,
			&f.DisplayRows, &f.DisplayCols, &f.DisplayWidth, &f.Comments, &f.ShowComments, &f.Indexed, &f.OrderNo,
			&f.ErrMsg, &f.StatSize, &columnProps, &f.ActionID, &f.referenceSource, &f.referenceTargetID, &f.referenceParentID,
			&displayProps, &visibleWhen, &f.ClearWhenHidden); e != nil {
			return nil, e
		}
		var source struct {
			Physical  bool   `json:"physical"`
			Key       string `json:"key"`
			Reference int64  `json:"reference_table"`
			Multiple  bool   `json:"multiple"`
		}
		if e = json.Unmarshal(src, &source); e != nil {
			return nil, e
		}
		f.DisplayType = strings.TrimPrefix(strings.ToLower(f.DisplayType), "obj_")
		f.applyColumnProps(columnProps)
		f.applyDisplayConfig(displayProps, visibleWhen, registry)
		f.Multiple = source.Multiple || f.DisplayType == "popup-multi" || f.DisplayType == "checkbox-group" || f.DisplayType == "multiselect" ||
			f.DisplayType == "legend-select" && f.DisplayProps["multiple"] == true
		f.Key = strings.ToLower(f.Original)
		f.Type = meta.Type(ct)
		f.ColType = ct
		f.DateTime = strings.HasPrefix(strings.ToUpper(ct), "DATETIME")
		f.Required = nullable == "N"
		f.Modifiable = mod == "Y"
		f.Reference = source.Reference
		// Only migration-published identifiers may be queried; metadata is never DDL.
		if m.SourceKey != "" {
			f.Type = meta.FavoriteFieldType(ct)
			f.Physical = true
			if f.Type == "boolean" && f.Default != nil {
				f.Default = strings.EqualFold(str(f.Default), "true")
			}
			if f.Key == "id" || readableScene(f) {
				f.Expr = meta.Quote(f.Key)
			}
		} else if registry.Check(name, f.Key) == nil {
			f.Physical = true
			f.Expr = meta.Quote(f.Key)
		} else {
			f.Key = source.Key
			if f.Key == "" {
				continue
			}
		}
		if !f.Physical {
			f.Modifiable = false
		}
		if f.Type == "text" {
			if n := lengthRE.FindStringSubmatch(ct); len(n) > 1 {
				fmt.Sscan(n[1], &f.MaxLength)
			}
		}
		if f.Default != nil && f.Type == "number" {
			var n float64
			if _, e := fmt.Sscan(str(f.Default), &n); e == nil {
				f.Default = n
			}
		}
		if refTable, exists := referenceTables[refcol]; exists {
			f.Reference = refTable
		}
		if f.referenceSource != "" && f.Reference == 0 {
			f.Reference = f.referenceTargetID
		}
		if f.Reference == 14275 {
			f.Reference = referenceTargetID(f.Reference)
		}

		if f.Key == "sys_org_id" && f.Physical && meta.IsOrganizationConfiguration(registry.Storage(name)) {
			f.configurationOrg = true
			f.Mask, f.Obtain, f.Modifiable = meta.OrganizationInput(f.Mask, f.Obtain, f.Modifiable)
			f.Required = false
			f.Default = "$SYS_ORG_ID$"
			for id, table := range registry.TableNames() {
				if table == "sys_org" {
					f.Reference = id
					break
				}
			}
		}
		if f.referenceSource == "" {
			f.ReferenceName = registry.TableName(f.Reference)
		}
		f.ReferenceDropdown = tableAKs[f.Reference].dropdown
		if ak, ok := tableAKs[f.Reference]; ok && f.ReferenceName != "" && ak.key != "" && registry.Check(f.ReferenceName, ak.key) == nil {
			f.RefTable, f.RefAKExpr = meta.DataRelation(ctx, f.ReferenceName), meta.Quote(ak.key)
			f.RefAKType, f.RefAKUpper = meta.Type(ak.coltype), ak.upper
		}
		f.SourceTable = name
		keys := catalog.ReferenceDependencies(f.ReferenceFilter, name)
		// The action chooser always needs its owner, including for retained G1
		// snapshots or a site that customized the original reference filter.
		if name == "sys_column" && f.Key == "action_id" && f.ReferenceName == "sys_action" && !slices.Contains(keys, "sys_table_id") {
			keys = append(keys, "sys_table_id")
		}
		if len(keys) > 0 {
			f.ReferenceParent = keys[0]
			f.ReferenceParents = keys
		}
		m.Fields = append(m.Fields, f)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	for i := range m.Fields {
		f := &m.Fields[i]
		if f.referenceParentID == 0 {
			continue
		}
		for _, parent := range m.Fields {
			if parent.ID == f.referenceParentID {
				f.ReferenceParent = parent.Key
				if !slices.Contains(f.ReferenceParents, parent.Key) {
					f.ReferenceParents = append(f.ReferenceParents, parent.Key)
				}
				break
			}
		}
	}
	if e := a.resolveFieldProps(ctx, m); e != nil {
		return nil, e
	}
	appendStandardView(m)
	appendLayoutLinks(m)
	// A placeholder keeps link columns in layouts until secureModel compiles them.
	for i := range m.Fields {
		if strings.Contains(m.Fields[i].Original, ";") {
			m.Fields[i].Expr = "NULL"
			m.Fields[i].Type = "text"
		}
	}
	for _, f := range m.Fields {
		if strings.EqualFold(f.Original, m.AK) {
			m.AK = f.Key
		}
		if strings.EqualFold(f.Original, m.DK) {
			m.DK = f.Key
		}
	}
	for i := range m.Layouts {
		l := &m.Layouts[i]
		convert := func(items []Selection) []Selection {
			out := []Selection{}
			for _, s := range items {
				original := strings.TrimPrefix(s.C, strings.ToUpper(name)+".")
				for _, f := range m.Fields {
					if f.Original == original && f.Expr != "" {
						s.Key = f.Key
						out = append(out, s)
						break
					}
				}
			}
			return out
		}
		l.Conditions = convert(l.Conditions)
		l.Selections = convert(l.Selections)
	}
	applyCatalog(m)
	if e = a.resolveTargetPaths(ctx, m); e != nil {
		return nil, e
	}
	for i := range m.Fields {
		m.Fields[i].resolveDisplaySetting()
		if !strings.Contains(m.Mask, "M") {
			m.Fields[i].Modifiable = false
		}
	}
	m.Tree, e = a.treeDefinition(ctx, m.ID)
	if e != nil {
		return nil, e
	}
	if e = a.checkLogicalModel(ctx, m); e != nil {
		return nil, e
	}
	m.StateField = registry.StateField(registry.Storage(name))
	m.WorkflowRoles = registry.WorkflowRoles(name)
	for _, key := range registry.WorkflowRoles(registry.Storage(name)) {
		if f := m.field(key); f != nil {
			f.Modifiable = false
			f.Obtain = "trigger"
			f.Required = false
			f.Default = nil
		}
	}
	if f := m.field(registry.StateField(registry.Storage(name))); f != nil && f.Key != "" {
		f.Modifiable = false
		f.Required = false
		f.Obtain = "trigger"
		f.Default = nil
	}
	if m.formRole == "catalog.form" {
		if f := m.field("form_profile_id"); f != nil {
			choices, err := a.db(ctx).Query(ctx, "select id,profile_key from xhsky_meta_runtime.sys_form_profile where enabled order by profile_key")
			if err != nil {
				return nil, err
			}
			profiles, err := pgx.CollectRows(choices, pgx.RowToStructByPos[profileChoice])
			if err != nil {
				return nil, err
			}
			f.ProfileChoices = &profiles
		}
	}
	adaptTableSQLModel(m)
	return m, nil
}

// splitRowURL reads “url” or “url:_target”; only http(s) and same-site paths are kept.
func splitRowURL(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	target := ""
	if i := strings.LastIndex(raw, ":_"); i > 0 {
		raw, target = raw[:i], raw[i+1:]
	}
	lower := strings.ToLower(raw)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") &&
		(!strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//")) {
		return "", ""
	}
	return raw, target
}

func (m *Model) workflowColumn(role string) string {
	if key := m.WorkflowRoles[role]; key != "" {
		return key
	}
	return role
}
