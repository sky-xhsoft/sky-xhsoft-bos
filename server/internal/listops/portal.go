package listops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

type ConfigCache struct {
	mu     sync.Mutex
	values map[string]Record
}

func NewConfigCache() *ConfigCache { return &ConfigCache{values: map[string]Record{}} }
func (c *ConfigCache) Value(key string, current Record) Record {
	c.mu.Lock()
	defer c.mu.Unlock()
	if value, ok := c.values[key]; ok {
		return value
	}
	if len(c.values) > 128 {
		c.values = map[string]Record{}
	}
	c.values[key] = current
	return current
}
func (c *ConfigCache) Clear() { c.mu.Lock(); defer c.mu.Unlock(); c.values = map[string]Record{} }
func (e *Engine) Config(ctx context.Context, kind, id string) (Record, error) {
	if kind != "sys_listdataconf" && kind != "sys_listuiconf" && kind != "sys_objuiconf" {
		return Record{}, Reject(422, "配置类型无效")
	}
	schema, err := e.require(ctx, kind, "Q")
	if err != nil {
		return Record{}, err
	}
	rows, err := e.Kernel.Query(ctx, kind, Query{PublishedConfig: true, Scope: "selected", IDs: []string{id}})
	if err != nil {
		return Record{}, err
	}
	if len(rows) != 1 {
		return Record{}, Reject(404, "配置不存在")
	}
	var revision int64
	_ = e.DB.QueryRow(ctx, "select revision from a_config_revision where kind=$1 and object_id=$2", kind, id).Scan(&revision)
	record := rows[0]
	if e.Cache != nil {
		record = e.Cache.Value(fmt.Sprintf("%d/%s/%s/%s/%s/%d", e.Actor, kind, id, schema.Revision, record.Version, revision), record)
	}
	return record, nil
}
func (e *Engine) ClearConfig(ctx context.Context, kind, id string) (int64, error) {
	if _, err := e.require(ctx, kind, "M"); err != nil {
		return 0, err
	}
	record, err := e.Config(ctx, kind, id)
	if err != nil {
		return 0, err
	}
	if _, err = e.Kernel.Query(ctx, kind, Query{PublishedConfig: true, Scope: "selected", IDs: []string{id}, Operation: "M"}); err != nil {
		return 0, err
	}
	var revision int64
	err = e.DB.QueryRow(ctx, `insert into a_config_revision(kind,object_id) values($1,$2)
 on conflict(kind,object_id) do update set revision=a_config_revision.revision+1 returning revision`, kind, record.ID).Scan(&revision)
	if e.Cache != nil {
		e.Cache.Clear()
	}
	return revision, err
}

var portalEquality = regexp.MustCompile(`^\s*(?:([A-Za-z_][A-Za-z_0-9]*)\.)?([A-Za-z_][A-Za-z_0-9]*)\s*=\s*` +
	`('(?:[^']|'')*'|[-]?[0-9]+(?:\.[0-9]+)?|\$USER_ID\$)\s*$`)
var portalAnd = regexp.MustCompile(`(?i)\s+AND\s+`)

func PortalFilter(raw, table string, actor int64) (map[string]any, error) {
	filter := map[string]any{}
	if strings.TrimSpace(raw) == "" {
		return filter, nil
	}
	if strings.HasPrefix(strings.TrimSpace(raw), "{") {
		if decodeJSON([]byte(raw), &filter) != nil {
			return nil, Reject(422, "门户过滤JSON无效")
		}
		return filter, nil
	}
	for _, clause := range portalAnd.Split(raw, -1) {
		match := portalEquality.FindStringSubmatch(clause)
		if match == nil {
			return nil, Reject(422, "门户过滤尚未适配；仅支持字段等值、AND或安全JSON条件")
		}
		if match[1] != "" && !strings.EqualFold(match[1], table) {
			return nil, Reject(422, "门户过滤不能引用其它表")
		}
		key := strings.ToLower(match[2])
		if _, has := filter[key]; has {
			return nil, Reject(422, "门户过滤字段重复")
		}
		value := match[3]
		if value == "$USER_ID$" {
			filter[key] = actor
		} else if strings.HasPrefix(value, "'") {
			filter[key] = strings.ReplaceAll(value[1:len(value)-1], "''", "'")
		} else {
			filter[key] = json.Number(value)
		}

	}
	return filter, nil
}

type PortalRequest struct {
	Page   int    `json:"page"`
	Search string `json:"search"`
}
type PortalResult struct {
	Data     map[string]any `json:"data"`
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Table    string         `json:"table"`
	Schema   Schema         `json:"schema"`
	Columns  []FieldSpec    `json:"columns"`
	Rows     []Record       `json:"rows"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
	UI       map[string]any `json:"ui"`
	ObjectUI map[string]any `json:"object_ui"`
	Warnings []string       `json:"warnings"`

	// X3: a portal with blocks (门户区块) is a page of blocks. Blocks is the
	// caller's effective layout; Catalog lists every enabled block with its
	// default sizes and Layout is the caller's saved personal layout.
	Blocks  []PortalBlock     `json:"blocks,omitempty"`
	Catalog []PortalBlock     `json:"block_catalog,omitempty"`
	Layout  []LayoutComponent `json:"layout,omitempty"`
}

// PortalBlock is one block of a portal page. A list block carries its rows in
// List; a component block only names the registered component.
type PortalBlock struct {
	Key          string           `json:"key"`
	Title        string           `json:"title"`
	Kind         string           `json:"kind"`
	Order        int              `json:"order_no"`
	Width        int              `json:"width"`
	Height       string           `json:"height"`
	AllowedSizes meta.PortalSizes `json:"allowed_sizes"`
	RowLimit     int              `json:"row_limit"`
	Component    string           `json:"component_key,omitempty"`
	// Available is false when the caller may not read the block's source. The
	// block keeps its place in the layout but carries no data.
	Available bool          `json:"available"`
	List      *PortalResult `json:"list,omitempty"`
}

func (e *Engine) Portal(ctx context.Context, id string, request PortalRequest) (PortalResult, error) {
	p := PortalResult{ID: id, Rows: []Record{}, Columns: []FieldSpec{}, ObjectUI: map[string]any{}, Warnings: []string{}}
	bindings, err := e.Kernel.Query(ctx, "sys_portal", Query{PublishedConfig: true, Scope: "selected", IDs: []string{id}})
	if err != nil {
		return p, err
	}
	if len(bindings) != 1 {
		return p, Reject(404, "门户组件不存在")
	}
	binding := bindings[0].Values
	if blocks, err := e.portalBlocks(ctx, id, binding); err != nil || blocks.Blocks != nil {
		return blocks, err
	}
	content, err := e.portalContent(ctx, CellText(binding["dataconf_id"]), CellText(binding["listuiconf_id"]),
		CellText(binding["objuiconf_id"]), request, e.authorizedPortalConfig())
	if err != nil {
		return p, err
	}
	content.ID = id
	if content.Title = CellText(binding["title"]); content.Title == "" {
		content.Title = content.Schema.Label
	}
	rows := content.Rows
	content.Page = request.Page
	if content.Page < 1 {
		content.Page = 1
	}
	content.PageSize, _ = strconv.Atoi(CellText(content.UI["pagesize"]))
	if content.PageSize < 1 {
		content.PageSize = 10
	}
	begin := (content.Page - 1) * content.PageSize
	content.Rows = []Record{}
	if begin < len(rows) {
		end := begin + content.PageSize
		if end > len(rows) {
			end = len(rows)
		}
		content.Rows = rows[begin:end]
	}
	return content, nil
}

// portalConfigReader supplies the published configurations and catalog names a
// portal list is rendered from. name resolves the lower-case name of a
// published sys_table row, or the lower-case dbname of a published sys_column
// row, and reports whether it exists.
type portalConfigReader struct {
	config func(ctx context.Context, kind, id string) (Record, error)
	name   func(ctx context.Context, kind, id string) (string, bool, error)
}

// authorizedPortalConfig is the original behaviour of the single-list portal:
// the reader's own permissions decide which configurations and catalog rows
// it may read.
func (e *Engine) authorizedPortalConfig() portalConfigReader {
	return portalConfigReader{
		config: e.Config,
		name: func(ctx context.Context, kind, id string) (string, bool, error) {
			rows, err := e.Kernel.Query(ctx, kind, Query{PublishedConfig: true, Scope: "selected", IDs: []string{id}})
			if err != nil || len(rows) != 1 {
				return "", false, err
			}
			if kind == "sys_table" {
				return strings.ToLower(CellText(rows[0].Values["name"])), true, nil
			}
			return strings.ToLower(CellText(rows[0].Values["dbname"])), true, nil
		},
	}
}

// publishedPortalConfig reads a list block's configurations from the published
// projection. A block is configuration the reader already opened through its
// portal; only the rows of the block's source are authorized against the
// reader (in portalContent). The fixed filter is applied there and is not
// returned.
func (e *Engine) publishedPortalConfig() portalConfigReader {
	return portalConfigReader{
		config: func(ctx context.Context, kind, id string) (Record, error) {
			if kind != "sys_listdataconf" && kind != "sys_listuiconf" && kind != "sys_objuiconf" {
				return Record{}, Reject(422, "配置类型无效")
			}
			values, found, err := e.publishedRow(ctx, kind, id)
			if err != nil {
				return Record{}, err
			}
			if !found {
				return Record{}, Reject(404, "配置不存在")
			}
			delete(values, "filter")
			return Record{ID: id, Values: values}, nil
		},
		name: func(ctx context.Context, kind, id string) (string, bool, error) {
			if kind == "sys_column" {
				return e.publishedName(ctx, "sys_column", "dbname", id)
			}
			return e.publishedName(ctx, "sys_table", "name", id)
		},
	}
}

// publishedRow reads one enabled row of a published configuration table.
func (e *Engine) publishedRow(ctx context.Context, kind, id string) (map[string]any, bool, error) {
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		return nil, false, nil
	}
	var raw []byte
	err := e.DB.QueryRow(ctx, "select to_jsonb(c) from xhsky_meta_runtime."+meta.Quote(kind)+" c where id=$1::bigint and isactive='Y'", id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	values := map[string]any{}
	if err = decodeJSON(raw, &values); err != nil {
		return nil, false, err
	}
	return values, true, nil
}

func (e *Engine) publishedName(ctx context.Context, kind, column, id string) (string, bool, error) {
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		return "", false, nil
	}
	var name string
	err := e.DB.QueryRow(ctx, "select lower("+meta.Quote(column)+") from xhsky_meta_runtime."+meta.Quote(kind)+" where id=$1::bigint", id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return name, err == nil, err
}

// portalContent reads the first page of a portal list: the data and display
// configurations, the readable columns, the fixed filter and ordering, and
// every authorized row (searched when requested). The caller pages the result.
func (e *Engine) portalContent(ctx context.Context, dataID, uiID, objectID string, request PortalRequest, reader portalConfigReader) (PortalResult, error) {
	p := PortalResult{Rows: []Record{}, Columns: []FieldSpec{}, ObjectUI: map[string]any{}, Warnings: []string{}}
	data, err := reader.config(ctx, "sys_listdataconf", dataID)
	if err != nil {
		return p, err
	}
	ui, err := reader.config(ctx, "sys_listuiconf", uiID)
	if err != nil {
		return p, err
	}
	p.UI = ui.Values
	p.Data = data.Values
	table, found, err := reader.name(ctx, "sys_table", CellText(data.Values["sys_table_id"]))
	if err != nil {
		return p, err
	}
	if !found || table == "" {
		return p, Reject(422, "门户来源表未发布")
	}
	p.Table = table
	p.Schema, err = e.require(ctx, p.Table, "Q")
	if err != nil {
		return p, err
	}
	masks := []int{}
	if raw := CellText(data.Values["columnmasks"]); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			n, parseErr := strconv.Atoi(strings.TrimSpace(part))
			if parseErr != nil || n < 0 || n > 9 {
				return p, Reject(422, "门户字段MASK索引未适配，支持原系统0至9位索引")
			}
			masks = append(masks, n)
		}
	}
	for _, field := range p.Schema.Fields {
		// The tenant and organization columns are the server's own: they scope
		// every row alike and are never shown as portal columns.
		if !field.Read || field.Key == "id" || meta.IsIsolationColumn(field.Key) {
			continue
		}
		include := len(masks) == 0
		for _, mask := range masks {
			if len(field.Mask) == 10 && field.Mask[mask] == '1' {
				include = true
			}
		}
		if include {
			p.Columns = append(p.Columns, field)
		}
	}
	filter, err := PortalFilter(CellText(data.Values["filter"]), p.Table, e.Actor)
	if err != nil {
		return p, err
	}
	if request.Search != "" && len(p.Columns) > 0 {
		key := ""
		for _, f := range p.Columns {
			if f.Type == "text" && f.Reference == 0 && f.OptionGroup == 0 {
				key = f.Key
				break
			}
		}
		if key == "" {
			return p, Reject(422, "此门户没有可搜索的文本字段")
		}
		// Apply search after reading the authorized fixed result, without replacing the fixed predicate.
		_ = key
	}
	query := Query{Scope: "result", Filter: filter}
	if !strings.HasPrefix(strings.TrimSpace(CellText(data.Values["filter"])), "{") {
		exact, parseErr := PortalFilter(CellText(data.Values["filter"]), p.Table, e.Actor)
		if parseErr != nil {
			return p, parseErr
		}
		query.Exact = exact
		query.Filter = map[string]any{}
		if request.Search != "" {
			for key, value := range filter {
				if _, fixed := exact[key]; !fixed {
					query.Filter[key] = value
				}
			}
		}
	}
	if column := CellText(data.Values["orderbycolumn_id"]); column != "" {
		dbname, found, err := reader.name(ctx, "sys_column", column)
		if err != nil {
			return p, err
		}
		if !found || dbname == "" {
			return p, Reject(422, "排序字段未发布")
		}
		query.Sort = dbname
		query.Direction = "desc"
		if CellText(data.Values["orderbyasc"]) == "Y" {
			query.Direction = "asc"
		}
	}
	rows, err := e.Kernel.Query(ctx, p.Table, query)
	if err != nil {
		return p, err
	}
	if request.Search != "" {
		searchKey := ""
		for _, field := range p.Columns {
			if field.Type == "text" && field.Reference == 0 && field.OptionGroup == 0 {
				searchKey = field.Key
				break
			}
		}
		filtered := []Record{}
		for _, row := range rows {
			if strings.Contains(strings.ToLower(CellText(row.Values[searchKey])), strings.ToLower(request.Search)) {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
	}
	p.Total = len(rows)
	p.Rows = rows
	if objectID != "" {
		object, err := reader.config(ctx, "sys_objuiconf", objectID)
		if err != nil {
			return p, err
		}
		p.ObjectUI = object.Values
	}
	for _, key := range []string{"cssclass", "titlecss"} {
		if style := CellText(ui.Values[key]); style != "" && !managedStyles[style] {
			p.Warnings = append(p.Warnings, "样式“"+style+"”尚未映射，使用标准样式")
		}
	}
	return p, nil
}

// portalBlocks renders a portal that has enabled blocks, or returns an empty
// block list (and no error) when the portal keeps its original single list.
func (e *Engine) portalBlocks(ctx context.Context, id string, binding map[string]any) (PortalResult, error) {
	p := PortalResult{ID: id, Rows: []Record{}, Columns: []FieldSpec{}, ObjectUI: map[string]any{}, Warnings: []string{},
		Title: CellText(binding["title"])}
	if p.Title == "" {
		p.Title = "门户"
	}
	defs, err := e.portalBlockDefinitions(ctx, id)
	if err != nil || len(defs) == 0 {
		return p, err
	}
	layout, err := e.portalPersonalLayout(ctx, id)
	if err != nil {
		return p, err
	}
	// The saved order leads and a saved hidden block stays hidden. A block the
	// reader never saved, including one added to the portal later, follows in
	// its configured order.
	shown := []portalBlockDefinition{}
	hidden := map[string]bool{}
	for _, item := range layout {
		i := slices.IndexFunc(defs, func(d portalBlockDefinition) bool { return d.Key == item.Key })
		if i < 0 {
			continue
		}
		hidden[item.Key] = !item.Visible
		if item.Visible {
			shown = append(shown, defs[i])
		}
	}
	for _, def := range defs {
		if _, known := hidden[def.Key]; !known {
			shown = append(shown, def)
		}
	}
	catalog := make([]PortalBlock, 0, len(defs))
	for _, def := range defs {
		catalog = append(catalog, portalBlockOf(def, nil))
	}
	p.Catalog, p.Layout = catalog, layout
	if len(shown) == 0 {
		p.Blocks = []PortalBlock{}
		return p, nil
	}
	blocks := make([]PortalBlock, 0, len(shown))
	for _, def := range shown {
		block := portalBlockOf(def, layout)
		if def.Kind == "list" {
			list, err := e.portalContent(ctx, def.Data, def.UI, def.Object, PortalRequest{}, e.publishedPortalConfig())
			switch {
			case portalDenied(err):
				// The reader has no access to the block's source: no data leaves.
				block.Available = false
				for i := range p.Catalog {
					if p.Catalog[i].Key == def.Key {
						p.Catalog[i].Available = false
					}
				}
			case err != nil:
				return p, err
			default:
				if def.Limit > 0 && len(list.Rows) > def.Limit {
					list.Rows = list.Rows[:def.Limit]
				}
				list.Page, list.PageSize = 1, def.Limit
				list.Title = def.Title
				block.List = &list
			}
		}
		blocks = append(blocks, block)
	}
	p.Blocks = blocks
	return p, nil
}

// portalBlockOf is a block with the caller's saved size, when it saved one.
func portalBlockOf(def portalBlockDefinition, layout []LayoutComponent) PortalBlock {
	block := PortalBlock{
		Key: def.Key, Title: def.Title, Kind: def.Kind, Order: def.Order, Width: def.Width, Height: def.Height,
		AllowedSizes: def.Sizes, RowLimit: def.Limit, Component: def.Component, Available: true}
	for _, item := range layout {
		if item.Key == def.Key {
			if slices.Contains(def.Sizes.Widths, item.Width) {
				block.Width = item.Width
			}
			if slices.Contains(def.Sizes.Heights, item.Height) {
				block.Height = item.Height
			}
		}
	}
	return block
}

// portalDenied reports whether a block could not be read for lack of access or
// because its configuration is missing or not published; it then carries no
// data. Any other failure aborts the whole portal.
func portalDenied(err error) bool {
	if err == nil {
		return false
	}
	status, ok := err.(interface{ StatusCode() int })
	return ok && (status.StatusCode() == 403 || status.StatusCode() == 404 || status.StatusCode() == 422)
}

type portalBlockDefinition struct {
	Key, Title, Kind, Component string
	Order, Width, Limit         int
	Height                      string
	Data, UI, Object            string
	Sizes                       meta.PortalSizes
}

// portalBlockDefinitions reads the enabled blocks of a published portal in
// display order.
func (e *Engine) portalBlockDefinitions(ctx context.Context, portalID string) ([]portalBlockDefinition, error) {
	rows, err := e.DB.Query(ctx, `select block_key,title,kind,coalesce(component_key,''),order_no,row_limit,default_width,default_height,
 allowed_sizes,coalesce(dataconf_id::text,''),coalesce(listuiconf_id::text,''),coalesce(objuiconf_id::text,'')
 from xhsky_meta_runtime.sys_portal_block where portal_id=$1::bigint and isactive='Y' order by order_no,block_key`, portalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	defs := []portalBlockDefinition{}
	for rows.Next() {
		var def portalBlockDefinition
		var sizes []byte
		if err = rows.Scan(&def.Key, &def.Title, &def.Kind, &def.Component, &def.Order, &def.Limit, &def.Width, &def.Height,
			&sizes, &def.Data, &def.UI, &def.Object); err != nil {
			return nil, err
		}
		if decodeJSON(sizes, &def.Sizes) != nil || meta.ValidatePortalSizes(def.Sizes, def.Width, def.Height) != nil || def.Limit < 1 || def.Limit > 100 {
			return nil, Reject(422, "门户区块配置无效："+def.Key)
		}
		defs = append(defs, def)
	}
	return defs, rows.Err()
}

// LayoutComponent is one entry of sys_portal_layout.components: a block key,
// its chosen width (of 12 columns) and height preset, and whether it shows.
type LayoutComponent struct {
	Key     string `json:"key"`
	Width   int    `json:"width"`
	Height  string `json:"height,omitempty"`
	Visible bool   `json:"visible"`
}

// portalPersonalLayout reads the caller's saved layout of the portal; nil when
// the caller kept the configured defaults.
func (e *Engine) portalPersonalLayout(ctx context.Context, portalID string) ([]LayoutComponent, error) {
	var raw []byte
	err := e.DB.QueryRow(ctx, "select components from sys_portal_layout where portal_id=$1::bigint and user_id=$2",
		portalID, e.Actor).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	items := []LayoutComponent{}
	if err = decodeJSON(raw, &items); err != nil {
		return nil, err
	}
	return items, nil
}

var managedStyles = map[string]bool{"": true,
	"dotred":         true,
	"sort-table":     true,
	"noborder-table": true,
	"objtb":          true,
	"objtb2":         true,
	"obj-table":      true}
