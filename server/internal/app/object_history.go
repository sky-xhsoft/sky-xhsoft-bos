package app

import (
	"github.com/jackc/pgx/v5"
	"net/http"
	"time"
)

func (a *App) recordObjectLog(r *http.Request, tx pgx.Tx, m *Model, id int64, action string) error {
	request, err := a.objectRequestJSON(r, tx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(r.Context(),
		"insert into w_object_log(table_id,object_id,actor_id,action,request) values($1,$2,$3,$4,$5)",
		m.ID, id, current(r).ID, action, request)
	return err
}
func (a *App) objectHistory(w http.ResponseWriter, r *http.Request) error {
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	if err = a.authorizeRecord(r, m.Name, "Q", id); err != nil {
		return err
	}
	for i := range m.Fields {
		if !(listopsKernel{app: a, request: r}).visibleField(r, m, m.Fields[i]) {
			m.Fields[i].Expr = ""
		}
	}
	all, err := a.model(r.Context(), m.Name)
	if err != nil {
		return err
	}
	page, err := bound(r.URL.Query().Get("page"), 1, 1000000)
	if err != nil {
		return err
	}
	var total int64
	if err = a.db(r.Context()).QueryRow(r.Context(), "select count(*) from w_object_log where table_id=$1 and object_id=$2", m.ID, id).Scan(&total); err != nil {
		return err
	}
	rows, err := a.db(r.Context()).Query(r.Context(), `select l.id,l.action,coalesce(u.display_name,'用户'),l.created_at,l.request
 from w_object_log l left join xhsky_user u on u.id=l.actor_id
 where l.table_id=$1 and l.object_id=$2 order by l.id desc limit 20 offset $3`, m.ID, id, (page-1)*20)
	if err != nil {
		return err
	}
	defer rows.Close()
	data := []map[string]any{}
	for rows.Next() {
		var key int64
		var action, actor string
		var at time.Time
		var request []byte
		if err = rows.Scan(&key, &action, &actor, &at, &request); err != nil {
			return err
		}
		data = append(data, map[string]any{"id": key, "action": action, "actor": actor, "time": at,
			"request": filterObjectRequest(request, m, all)})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	write(w, 200, map[string]any{"rows": data, "total": total})
	return nil
}
