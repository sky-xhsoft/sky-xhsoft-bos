package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
	"xh-sky/server/migrations"
)

const imageCleanupQueue int64 = 185600

// EnsureImageCleanupSchedule runs after seed, when the worker starts. Do not
// reset an existing instance, queue's enabled flag or an operator's run-as choice.
func (a *App) EnsureImageCleanupSchedule(ctx context.Context) error {
	tx, err := security.BeginPolicy(ctx, a.db(ctx), false)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var user, client, org int64
	err = tx.QueryRow(ctx, `select u.id,u.sys_client_id,u.sys_org_id
		from public.xhsky_user u join public.b_security_admin a on a.user_id=u.id
		where u.isactive and u.sys_client_id>0 and u.sys_org_id>0
		and not exists(select from public.sys_pinstance where id=$1)
		order by u.id limit 1 for share of u,a`, imageCleanupQueue).Scan(&user, &client, &org)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if err = security.CheckBusinessOrganization(ctx, tx, client, org); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `insert into public.sys_pinstance(id,sys_client_id,sys_org_id,sys_processqueue_id,
		sys_process_id,sys_user_id,orderno,state,record_no) values($1,$2,$3,$1,$1,$4,10,'U','图片清理')
		on conflict(id) do nothing`, imageCleanupQueue, client, org, user); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) cleanupImageJob(ctx context.Context, tx pgx.Tx, rc system.RunContext) (system.JobResult, error) {
	subject, err := security.LoadSubject(ctx, tx, rc.Subject.UserID)
	if err != nil {
		return system.JobResult{}, err
	}
	if err = security.Capability(ctx, tx, subject, "metadata.publish"); err != nil {
		return system.JobResult{}, err
	}
	deleted, columns, err := cleanupImages(ctx, tx)
	receipt, _ := json.Marshal(map[string]any{"deleted": deleted, "columns": columns, "grace_hours": 24})
	return system.JobResult{Message: fmt.Sprintf("已清理%d个未引用文件，检查%d列", deleted, columns), Receipt: receipt}, err
}

// Include physical image columns from the publication, even when inactive, with
// no UI/tenant scope, so a hidden reference still protects the file.
func imageReferenceColumns(ctx context.Context, tx pgx.Tx) ([]string, error) {
	registry, err := meta.TransactionRegistry(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select lower(t.name),lower(c.dbname),lower(c.displaytype),
 exists(select from pg_attribute a where a.attrelid=to_regclass('public.' || quote_ident(lower(real.name)))
 and a.attname=lower(c.dbname) and a.attnum>0 and not a.attisdropped)
 from xhsky_meta_runtime.sys_column c join xhsky_meta_runtime.sys_table t on t.id=c.sys_table_id
 left join xhsky_meta_runtime.sys_table real on real.id=t.realtable_id where lower(c.displaytype) in ('image','obj_image','file','obj_file','richtext')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var table, column, display string
		var hasBaseColumn bool
		if err = rows.Scan(&table, &column, &display, &hasBaseColumn); err != nil {
			return nil, err
		}
		if _, physical := meta.PhysicalColumn(column); !registry.HasTable(table) || !physical || migrations.SensitiveColumn(column) {
			continue
		}
		storage := registry.Storage(table)
		// Logical projections can have view-only columns. For an actual base
		// column, even disabled/out-of-view rows must protect the file.
		if storage != table && !hasBaseColumn {
			storage = table
		}
		predicate := "not exists (select 1 from " + meta.Quote(storage) + " where " + meta.Quote(column) + "::text = '/api/files/' || f.id)"
		if display == "richtext" {
			// Exact id boundary; matches historical HTML (both quote styles) and links.
			// Keep this branch isolated from the image/file equality predicate for cx2.
			predicate = "not exists (select 1 from " + meta.Quote(storage) + " where " + meta.Quote(column) +
				`::text ~ ('/api/files/' || f.id || '([^0-9a-f]|$)'))`
		}
		seen[predicate] = true
		if relation := meta.RuntimeRelation(storage); relation != meta.Quote(storage) {
			seen[strings.Replace(predicate, "from "+meta.Quote(storage)+" where", "from "+relation+" where", 1)] = true
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	predicates := make([]string, 0, len(seen))
	for predicate := range seen {
		predicates = append(predicates, predicate)
	}
	sort.Strings(predicates)
	return predicates, nil
}

// The same lock is held by all HTTP business transactions and C workers. Keep
// it exclusive from scanning through commit; on any error the worker rolls back.
func cleanupImages(ctx context.Context, tx pgx.Tx) (int64, int, error) {
	if _, err := tx.Exec(ctx, "select id from b_policy_state where id=1 for update"); err != nil {
		return 0, 0, err
	}
	predicates, err := imageReferenceColumns(ctx, tx)
	if err != nil || len(predicates) == 0 {
		return 0, len(predicates), err
	}
	sql := `with candidates as (select f.id from xhsky_upload_file f
 where f.creationdate < now()-interval '24 hours' and f.last_uploaded_at < now()-interval '24 hours' and ` +
		strings.Join(predicates, " and ") + ` order by f.last_uploaded_at,f.id limit 200 for update)
 delete from xhsky_upload_file f using candidates c where f.id=c.id`
	tag, err := tx.Exec(ctx, sql)
	return tag.RowsAffected(), len(predicates), err
}

func validateUploadedField(r *http.Request, tx pgx.Tx, subject security.Subject, value any, display string) error {
	url, ok := value.(string)
	if !ok || !uploadedFileURL.MatchString(url) {
		return nil
	}
	var exists bool
	err := tx.QueryRow(r.Context(), "select exists(select 1 from xhsky_upload_file where id=$1 and sys_client_id=$2 and ($3<>'image' or kind='image'))",
		strings.TrimPrefix(url, uploadPath+"/"), subject.ClientID, display).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return fail(422, "上传文件不存在、用途不匹配或已过期，请重新上传")
	}
	return nil
}
