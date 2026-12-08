package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/security"
)

// sheetNumber takes the next number of the field's SYS_SEQUENCE (C2, ShtNoColumnObtain).
// The sequence is looked up by name for the user's client (or a shared one). A field
// with missing configuration reports the field and configured name. Pass the saving
// transaction explicitly: AllocateNumber's nested transaction is a savepoint.
func (a *App) sheetNumber(r *http.Request, tx pgx.Tx, f Field) (any, error) {
	name := strings.TrimSpace(f.Sequence)
	if name == "" {
		return nil, fail(422, f.Label+"：未配置单据编号生成器名称")
	}
	ctx := r.Context()
	db := tx
	subject, err := security.LoadSubject(ctx, db, current(r).ID)
	if err != nil {
		return nil, err
	}
	var id int64
	err = db.QueryRow(ctx, `select id from xhsky_meta_runtime.sys_sequence where upper(name)=upper($1) and isactive='Y'
 and coalesce(sys_client_id,0) in (0,$2) and `+security.ConfigurationReadPredicate("sys_org_id", "$2", "$3")+
		` order by sys_client_id nulls last, id limit 1`, name, subject.ClientID, subject.OrgID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fail(422, f.Label+"：单据编号生成器不存在或不可用："+name)
	}
	if err != nil {
		return nil, err
	}
	raw := make([]byte, 12)
	if _, err = rand.Read(raw); err != nil {
		return nil, err
	}
	value, err := catalog.AllocateNumber(ctx, db, id, "sheetno-"+hex.EncodeToString(raw), time.Now())
	if err != nil {
		var e *security.Error
		if errors.As(err, &e) {
			return nil, fail(422, f.Label+"：单据编号生成器 "+name+" "+e.Error())
		}
		return nil, err
	}
	return value, nil
}
