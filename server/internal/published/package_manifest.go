package published

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/packagebundle"
)

func init() { RegisterValidator(validatePackageManifests) }

func validatePackageManifests(ctx context.Context, tx pgx.Tx, s Snapshot) ([]Issue, error) {
	var issues []Issue
	if _, exists := s["sys_package_manifest"]; !exists {
		return nil, nil
	}
	// A deployment may be creating the first runtime projection of migration 1025.
	var ready bool
	if err := tx.QueryRow(ctx, "select to_regclass('xhsky_meta_runtime.sys_package_manifest') is not null").Scan(&ready); err != nil {
		return nil, err
	}
	if ready {
		rows, err := tx.Query(ctx, `select p.package_key,p.version from xhsky_meta_runtime.sys_package_manifest p left join public.sys_package_manifest d
    on (p.id,p.sys_client_id,p.package_key,p.version)=(d.id,d.sys_client_id,d.package_key,d.version)
    where d.manifest is distinct from p.manifest`)
		if err != nil {
			return nil, err
		}
		immutable, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Issue, error) {
			var key string
			var version int
			err := row.Scan(&key, &version)
			return Issue{Table: key, Field: "version", Reason: fmt.Sprintf("已发布的包版本 %d 不可更改或删除", version)}, err
		})
		if err != nil {
			return nil, err
		}
		issues = append(issues, immutable...)
	}
	for _, row := range s["sys_package_manifest"] {
		raw, err := json.Marshal(row["manifest"])
		if err != nil {
			return nil, err
		}
		var m packagebundle.Manifest
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&m); err == nil {
			if m.Key != text(row["package_key"]) || int64(m.Version) != integer(row["version"]) {
				err = fmt.Errorf("清单键或版本与记录不一致")
			} else {
				_, err = m.Plan()
			}
		}
		if err != nil {
			issues = append(issues, Issue{Table: text(row["package_key"]), Field: "manifest", Reason: err.Error()})
		}
	}
	return issues, nil
}
