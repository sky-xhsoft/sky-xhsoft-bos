package app

import (
	"crypto/sha256"
	"encoding/hex"
	stdhash "hash"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/report"
	"xh-sky/server/internal/security"
)

type reportSnapshotProjection struct {
	fields     []int64
	references []int
	sql        string
}

func reportSnapshotDenied() error {
	return fail(403, "历史结果的字段或关联来源当前不可读取，请重新查询")
}

// The field IDs bind the snapshot to its original projection. For linked values,
// the SQL records the identity of each hop reached under the current Q scope.
func (a *App) reportSnapshotProjection(r *http.Request, m *Model, cube report.Cube, args *[]any) (reportSnapshotProjection, error) {
	var p reportSnapshotProjection
	expressions := []string{}
	add := func(f Field, path []string) error {
		index := len(p.fields)
		p.fields = append(p.fields, f.ID)
		if f.Reference > 0 {
			path = append(path, "")
		}
		if len(path) < 2 {
			return nil
		}
		expr, err := a.referenceChainExpr(r, m, path, args, &Field{}, true)
		if err != nil {
			return err
		}
		if expr == "" {
			return reportSnapshotDenied()
		}
		p.references = append(p.references, index)
		expressions = append(expressions, "("+expr+")::text")
		return nil
	}
	for _, dim := range cube.Dimensions {
		// Resolve permissions without reserving parameters for an unused value expression.
		var unused []any
		f, err := a.reportField(r, m, dim.ColumnLink, &unused)
		if err != nil {
			return p, err
		}
		_, path, _ := strings.Cut(dim.ColumnLink, ".")
		if err = add(f, strings.Split(path, ";")); err != nil {
			return p, err
		}
	}
	for _, id := range cube.ValueColumns {
		i := slices.IndexFunc(m.Fields, func(f Field) bool { return f.ID == id })
		if i < 0 || !m.Fields[i].Physical || m.Fields[i].Expr == "" || !readableScene(m.Fields[i]) {
			return p, reportSnapshotDenied()
		}
		f := m.Fields[i]
		if err := add(f, []string{f.Key}); err != nil {
			return p, err
		}
	}
	p.sql = "array[" + strings.Join(expressions, ",") + "]::text[]"
	return p, nil
}

func reportReferenceDigest(h stdhash.Hash, references []*string) {
	for _, reference := range references {
		if reference != nil {
			_, _ = h.Write([]byte(*reference))
		}
		_, _ = h.Write([]byte{0})
	}
}

func (a *App) reportSnapshotFieldsAllowed(r *http.Request, template int64, m *Model, source *reportSnapshotSource, cube report.Cube) error {
	ctx := r.Context()
	db := a.db(ctx)
	sub, err := security.LoadSubject(ctx, db, current(r).ID)
	if err != nil {
		return err
	}
	ids := make([]int64, 0, len(cube.Facts))
	for _, f := range cube.Facts {
		if f.Grade > int64(sub.Grade) {
			return reportSnapshotDenied()
		}
		ids = append(ids, f.ID)
	}
	var visible int
	err = db.QueryRow(ctx, `select count(*) from xhsky_meta_runtime.re_cxtab_fact
		where re_cxtab_id=$1 and id=any($2::bigint[]) and isactive='Y' and coalesce(sgrade,0)<=$3`,
		template, ids, sub.Grade).Scan(&visible)
	if err != nil {
		return err
	}
	if visible != len(ids) || cube.SourceRows != int64(len(source.IDs)) {
		return reportSnapshotDenied()
	}
	args := []any{source.IDs}
	p, err := a.reportSnapshotProjection(r, m, cube, &args)
	if err != nil {
		return err
	}
	if source.ReferenceDigest == "" {
		if len(p.references) > 0 {
			return reportSnapshotDenied()
		}
		return nil
	}
	if !slices.Equal(p.fields, source.Fields) {
		return reportSnapshotDenied()
	}
	h := sha256.New()
	if len(p.references) > 0 && len(source.IDs) > 0 {
		rows, err := db.Query(ctx, "select "+p.sql+" from unnest($1::bigint[]) with ordinality as saved(row_id,ordinal) join "+
			meta.DataRelation(ctx, m.Name)+" on "+meta.Quote(m.Name)+".id=saved.row_id order by saved.ordinal", args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			references, err := pgx.RowTo[[]*string](rows)
			if err != nil {
				return err
			}
			reportReferenceDigest(h, references)
		}
		if err = rows.Err(); err != nil {
			return err
		}
	}
	if hex.EncodeToString(h.Sum(nil)) != source.ReferenceDigest {
		return reportSnapshotDenied()
	}
	return nil
}
