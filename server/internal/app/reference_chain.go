package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"

	"xh-sky/server/internal/meta"
)

// referenceChain compiles only published column links. Each hop independently
// checks table, column and row access; aliases also support self references.
func (a *App) referenceChain(r *http.Request, m *Model, path []string, args *[]any, result *Field) (string, error) {
	return a.referenceChainExpr(r, m, path, args, result, false)
}

func (a *App) referenceChainExpr(r *http.Request, m *Model, path []string, args *[]any, result *Field, identity bool) (string, error) {
	// A snapshot can require one additional hop for a terminal foreign key.
	if len(path) < 2 || len(path) > 8 && (!identity || len(path) > 9) {
		return "", nil
	}
	var visit func(*Model, string, int) (string, error)
	visit = func(current *Model, alias string, depth int) (string, error) {
		key := strings.ToLower(path[depth])
		if identity && depth == len(path)-1 && key == "" {
			// An opaque witness requires target row access, even when its ID
			// field is hidden. The referring field was checked at the prior hop.
			return "'[]'::jsonb", nil
		}
		f := current.field(key)
		d, err := a.decision(r, current.Name, "Q", nil)
		if err != nil {
			return "", err
		}
		if f == nil || !f.Physical || !d.Allowed || !d.Fields[key].Visible {
			return "", nil
		}
		value := meta.Quote(alias) + "." + meta.Quote(key)
		if depth == len(path)-1 {
			if identity {
				return fmt.Sprintf("jsonb_build_array(%d)", f.ID), nil
			}
			result.Type, result.Reference, result.ReferenceName = f.Type, f.Reference, f.ReferenceName
			result.DateTime = f.DateTime
			result.referenceSource = f.referenceSource
			result.referenceTargetID = f.referenceTargetID
			return value, nil
		}
		target := meta.TableName(referenceTargetID(f.Reference))
		if f.referenceSource != "" || target == "" {
			return "", nil
		}
		td, err := a.decision(r, target, "Q", nil)
		if err != nil || !td.Allowed {
			return "", err
		}
		next, err := a.model(r.Context(), target)
		if err != nil {
			return "", err
		}
		nextAlias := fmt.Sprintf("b_ref_%d", depth)
		expr, err := visit(next, nextAlias, depth+1)
		if err != nil || expr == "" {
			return "", err
		}
		scope, more, err := a.scope(r, target, "Q", len(*args))
		if err != nil {
			return "", err
		}
		*args = append(*args, more...)
		scope = strings.ReplaceAll(scope, meta.Quote(target)+".", meta.Quote(nextAlias)+".")
		if identity {
			// JSON concatenation propagates SQL NULL if any hop becomes invisible.
			expr = fmt.Sprintf("jsonb_build_array(%d,%d,%s.id) || %s", f.ID, f.Reference, meta.Quote(nextAlias), expr)
		}
		return "(select " + expr + " from " + meta.DataRelation(r.Context(), target) + " " + meta.Quote(nextAlias) +
			" where " + meta.Quote(nextAlias) + ".id=" + value + " AND " + scope + ")", nil
	}
	return visit(m, m.Name, 0)
}

// QLC links need no physical SYS_COLUMN entry. Their capability is the
// intersection of every traversed column, and they are always read-only.
func appendLayoutLinks(m *Model) {
	seen := map[string]bool{}
	for _, f := range m.Fields {
		seen[f.Original] = true
	}
	for _, layout := range m.Layouts {
		items := append(append([]Selection{}, layout.Conditions...), layout.Selections...)
		for _, order := range layout.Orders {
			items = append(items, Selection{C: order.C})
		}
		for _, item := range items {
			original := strings.TrimPrefix(item.C, strings.ToUpper(m.Name)+".")
			if seen[original] || !strings.Contains(original, ";") {
				continue
			}
			seen[original] = true
			digest := sha256.Sum256([]byte(original))
			m.Fields = append(m.Fields, Field{Link: true, Original: original, Key: "link_" + hex.EncodeToString(digest[:8]),
				Label: item.D, Type: "text", Mask: "0010111111", SourceTable: m.Name, Expr: "NULL"})
		}
	}
}
