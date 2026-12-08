package system

import (
	"context"
	"encoding/json"

	"io"
	"mime"
	"net/http"
	"strconv"
	"time"
	"xh-sky/server/internal/meta"

	"github.com/jackc/pgx/v5"
)

type HTTPHandler func(http.ResponseWriter, *http.Request, Subject) error
type Registrar func(string, HTTPHandler)

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func readBody(w http.ResponseWriter, r *http.Request, value any) error {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return problem(415, "请使用JSON请求")
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.UseNumber()
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return problem(400, "请求JSON无效")
	}
	if d.Decode(&struct{}{}) != io.EOF {
		return problem(400, "仅允许一个JSON对象")
	}
	return nil
}
func (s *Service) RegisterHTTP(register Registrar) {
	for _, link := range []string{"origin", "attachment"} {
		register("GET /api/c/messages/{id}/"+link, func(w http.ResponseWriter, r *http.Request, sub Subject) error {
			id, err := stringID(r.PathValue("id"))
			if err != nil {
				return err
			}
			out, err := s.MessageLink(r.Context(), sub, id, link == "attachment")
			if err == nil {
				respond(w, 200, out)
			}
			return err
		})
	}
	register("GET /api/c/jobs/queues/{id}/status", s.queueStatusHTTP)
	register("POST /api/c/jobs/runs/{id}/resolve", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		var b struct {
			Version int64  `json:"version"`
			Outcome string `json:"outcome"`
			Reason  string `json:"reason"`
			Receipt string `json:"receipt"`
		}
		if err := readBody(w, r, &b); err != nil {
			return err
		}
		err := s.ResolveUnknown(r.Context(), sub, r.PathValue("id"), b.Version, b.Outcome, b.Reason, b.Receipt)
		if err == nil {
			respond(w, 200, map[string]bool{"ok": true})
		}
		return err
	})
	register("GET /api/c/me/options", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		value, err := s.GetOptions(r.Context(), sub)
		if err == nil {
			respond(w, 200, value)
		}
		return err
	})
	register("PATCH /api/c/me/options", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		var body struct {
			Values  map[string]string `json:"values"`
			Version int64             `json:"version"`
		}
		if err := readBody(w, r, &body); err != nil {
			return err
		}
		value, err := s.SaveOptions(r.Context(), sub, body.Values, body.Version)
		if err == nil {
			respond(w, 200, value)
		}
		return err
	})
	register("POST /api/c/me/password", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		var body struct {
			Old string `json:"old_password"`
			P1  string `json:"password1"`
			P2  string `json:"password2"`
		}
		if err := readBody(w, r, &body); err != nil {
			return err
		}
		if err := s.ChangePassword(r.Context(), sub, body.Old, body.P1, body.P2); err != nil {
			return err
		}
		respond(w, 200, map[string]any{"reauth_required": true, "message": "密码已修改，请重新登录"})
		return nil
	})
	register("GET /api/c/jobs/handlers", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		if err := s.Authorize(r.Context(), sub, "sys_process", "Q"); err != nil {
			return err
		}
		s.mu.RLock()
		defer s.mu.RUnlock()
		out := []map[string]any{}
		for _, h := range s.registry {
			out = append(out, map[string]any{"key": h.spec.Key, "version": h.spec.Version})
		}
		respond(w, 200, out)
		return nil
	})
	register("POST /api/c/jobs/cron/preview", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		if err := s.Authorize(r.Context(), sub, "sys_trigger", "Q"); err != nil {
			return err
		}
		var b struct {
			Cron     string `json:"cron"`
			Timezone string `json:"timezone"`
			Count    int    `json:"count"`
		}
		if err := readBody(w, r, &b); err != nil {
			return err
		}
		if b.Count == 0 {
			b.Count = 5
		}
		value, err := PreviewCron(b.Cron, b.Timezone, time.Now(), b.Count)
		if err == nil {
			respond(w, 200, value)
		}
		return err
	})
	register("POST /api/c/jobs/triggers/{id}/check", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		r = r.WithContext(meta.WithDraftData(r.Context()))
		id, err := stringID(r.PathValue("id"))
		if err != nil {
			return err
		}
		var out map[string]any
		err = s.transact(r.Context(), func(tx pgx.Tx) error {
			if e := s.Auth.Authorize(r.Context(), tx, sub, Resource{Table: "sys_trigger", ID: id}, "Q"); e != nil {
				return e
			}
			row, e := s.scopedRow(r.Context(), tx, sub, "sys_trigger", id, false)
			if e != nil {
				return e
			}
			out, e = PreviewCron(textValue(row["cron"]), textValue(row["timezone"]), time.Now(), 5)
			return e
		})
		if err == nil {
			respond(w, 200, out)
		}
		return err
	})
	for _, action := range []string{"start", "stop"} {
		register("POST /api/c/jobs/queues/{id}/"+action,
			func(w http.ResponseWriter, r *http.Request, sub Subject) error {
				id, e := stringID(r.PathValue("id"))
				if e != nil {
					return e
				}
				var b struct {
					Version int64 `json:"version"`
				}
				if e = readBody(w, r, &b); e != nil {
					return e
				}
				value, e := s.QueueControl(r.Context(), sub, id, b.Version, action == "start")
				if e == nil {
					respond(w, 200, value)
				}
				return e
			})
	}
	register("GET /api/c/jobs/processes/{id}/parameters", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		id, e := stringID(r.PathValue("id"))
		if e != nil {
			return e
		}
		var out []ProcessParameter
		e = s.transact(r.Context(), func(tx pgx.Tx) error {
			if x := s.Auth.Authorize(r.Context(), tx, sub, Resource{Table: "sys_process", ID: id}, "Q"); x != nil {
				return x
			}
			if _, x := s.runtimeRow(r.Context(), tx, sub, "sys_process", id, false); x != nil {
				return x
			}
			var x error
			out, x = processParameters(r.Context(), tx, sub, id)
			return x
		})
		if e == nil {
			respond(w, 200, out)
		}
		return e
	})
	register("POST /api/c/jobs/processes/{id}/instances", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		id, e := stringID(r.PathValue("id"))
		if e != nil {
			return e
		}
		var b struct {
			Queue   int64          `json:"queue_id"`
			Version int64          `json:"version"`
			Record  string         `json:"record_no"`
			Params  map[string]any `json:"params"`
		}
		if e = readBody(w, r, &b); e != nil {
			return e
		}
		instance, e := s.CreateInstance(r.Context(), sub, id, b.Queue, b.Version, b.Record, b.Params, r.Header.Get("Idempotency-Key"))
		if e == nil {
			respond(w, 201, map[string]any{"instance_id": instance, "state": "U", "message": "任务已生成"})
		}
		return e
	})
	register("POST /api/c/jobs/instances/{id}/run-now", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		id, e := stringID(r.PathValue("id"))
		if e != nil {
			return e
		}
		var b struct {
			Version int64 `json:"version"`
		}
		if e = readBody(w, r, &b); e != nil {
			return e
		}
		run, e := s.RunNow(r.Context(), sub, id, b.Version, r.Header.Get("Idempotency-Key"))
		if e == nil {
			respond(w, 202, run)
		}
		return e
	})
	register("GET /api/c/jobs/instances/{id}/runs", s.runsHTTP)
	register("GET /api/c/jobs/runs/{id}", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		value, e := s.readRun(r.Context(), sub, r.PathValue("id"))
		if e == nil {
			respond(w, 200, value)
		}
		return e
	})
	register("GET /api/c/jobs/runs/{id}/logs", s.logsHTTP)
	register("POST /api/c/jobs/runs/{id}/cancel", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		var b struct {
			Version int64 `json:"version"`
		}
		if e := readBody(w, r, &b); e != nil {
			return e
		}
		e := s.transact(r.Context(), func(tx pgx.Tx) error { return s.CancelTx(r.Context(), tx, sub, r.PathValue("id"), b.Version) })
		if e == nil {
			respond(w, 202, map[string]any{"message": "取消请求已记录"})
		}
		return e
	})
	register("POST /api/c/jobs/runs/{id}/retry", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		ref, e := s.Retry(r.Context(), sub, r.PathValue("id"), r.Header.Get("Idempotency-Key"))
		if e == nil {
			respond(w, 202, ref)
		}
		return e
	})
	register("GET /api/c/parameters/{id}/effective", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		id, e := stringID(r.PathValue("id"))
		if e != nil {
			return e
		}
		out, e := s.EffectiveParameter(r.Context(), sub, id, r.URL.Query().Get("table"))
		if e == nil {
			respond(w, 200, out)
		}
		return e
	})
	for _, action := range []string{"submit", "unsubmit", "send-now"} {
		register("POST /api/c/notices/{id}/"+action,
			func(w http.ResponseWriter, r *http.Request, sub Subject) error {
				id, e := stringID(r.PathValue("id"))
				if e != nil {
					return e
				}
				var b struct {
					Version int64 `json:"version"`
				}
				if e = readBody(w, r, &b); e != nil {
					return e
				}
				out, e := s.NoticeAction(r.Context(), sub, id, b.Version, action, r.Header.Get("Idempotency-Key"))
				if e == nil {
					respond(w, 202, out)
				}
				return e
			})
	}
	register("POST /api/c/messages/copy-send", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		var b struct {
			IDs      []int64 `json:"ids"`
			Versions []int64 `json:"versions"`
		}
		if e := readBody(w, r, &b); e != nil {
			return e
		}
		out, e := s.CopyMessages(r.Context(), sub, b.IDs, b.Versions, r.Header.Get("Idempotency-Key"))
		if e == nil {
			respond(w, 202, out)
		}
		return e
	})
	register("POST /api/c/messages/{id}/active", func(w http.ResponseWriter, r *http.Request, sub Subject) error {
		id, e := stringID(r.PathValue("id"))
		if e != nil {
			return e
		}
		var b struct {
			Version int64 `json:"version"`
			Active  bool  `json:"active"`
		}
		if e = readBody(w, r, &b); e != nil {
			return e
		}
		e = s.VoidMessage(r.Context(), sub, id, b.Version, b.Active)
		if e == nil {
			respond(w, 200, map[string]bool{"ok": true})
		}
		return e
	})
}
func (s *Service) readRun(ctx context.Context, sub Subject, id string) (map[string]any, error) {
	var out map[string]any
	err := s.transact(ctx, func(tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, "select to_jsonb(r)-'params' from xhsky_c_job_run r where id=$1 and tenant_id=$2 and "+runOrganization,
			id, sub.TenantID, sub.OrgID).Scan(&raw); err != nil {
			return problem(404, "运行不存在")
		}
		var e error
		out, e = decodeObject(raw)
		if e != nil {
			return e
		}
		out["id"] = textValue(out["id"])
		if h, e := s.resolve(textValue(out["handler_key"]), textValue(out["handler_version"])); e == nil {
			out["retry_safe"] = h.spec.RetrySafe
		}
		attempts, e := tx.Query(ctx, "select to_jsonb(a) from xhsky_c_job_attempt a where run_id=$1 order by attempt_no", id)
		if e != nil {
			return e
		}
		history := []json.RawMessage{}
		for attempts.Next() {
			var b []byte
			if e = attempts.Scan(&b); e != nil {
				attempts.Close()
				return e
			}
			history = append(history, b)
		}
		e = attempts.Err()
		attempts.Close()
		if e != nil {
			return e
		}
		out["attempts"] = history
		return s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_pinstance", ID: integer(out["instance_id"])}, "Q")
	})
	return out, err
}
func (s *Service) runsHTTP(w http.ResponseWriter, r *http.Request, sub Subject) error {
	id, e := stringID(r.PathValue("id"))
	if e != nil {
		return e
	}
	if e = s.transact(r.Context(), func(tx pgx.Tx) error {
		if err := s.Auth.Authorize(r.Context(), tx, sub, Resource{Table: "sys_pinstance", ID: id}, "Q"); err != nil {
			return err
		}
		_, err := s.scopedRow(r.Context(), tx, sub, "sys_pinstance", id, false)
		return err
	}); e != nil {
		return e
	}
	rows, e := s.db(r.Context()).Query(r.Context(), `select to_jsonb(r)-'params' from xhsky_c_job_run r where instance_id=$1 and tenant_id=$2 and `+runOrganization+
		` order by id desc limit 100`, id, sub.TenantID, sub.OrgID)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var b []byte
		if e = rows.Scan(&b); e != nil {
			return e
		}
		out = append(out, b)
	}
	if e = rows.Err(); e == nil {
		respond(w, 200, out)
	}
	return e
}
func (s *Service) logsHTTP(w http.ResponseWriter, r *http.Request, sub Subject) error {
	if _, err := s.readRun(r.Context(), sub, r.PathValue("id")); err != nil {
		return err
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after_seq"), 10, 64)
	rows, e := s.db(r.Context()).Query(r.Context(), `select to_jsonb(l) from xhsky_c_job_log l where run_id=$1 and seq>$2 order by seq limit 100`,
		r.PathValue("id"), after)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var b []byte
		if e = rows.Scan(&b); e != nil {
			return e
		}
		out = append(out, b)
	}
	if e = rows.Err(); e == nil {
		respond(w, 200, out)
	}
	return e
}
func (s *Service) queueStatusHTTP(w http.ResponseWriter, r *http.Request, sub Subject) error {
	id, err := stringID(r.PathValue("id"))
	if err != nil {
		return err
	}
	var out map[string]any
	err = s.transact(r.Context(), func(tx pgx.Tx) error {
		if e := s.Auth.Authorize(r.Context(), tx, sub, Resource{Table: "sys_processqueue", ID: id}, "Q"); e != nil {
			return e
		}
		row, e := s.scopedRow(r.Context(), tx, sub, "sys_processqueue", id, false)
		if e != nil {
			return e
		}
		var runID, status *string
		e = tx.QueryRow(r.Context(), `select id::text,status from xhsky_c_job_run where queue_id=$1
 and tenant_id=$2 and status in('queued','running','retry_wait','unknown') order by id limit 1`, id, sub.TenantID).Scan(&runID, &status)
		if e != nil && e != pgx.ErrNoRows {
			return e
		}
		scheduler := "stopped"
		if row["enabled"] == true {
			scheduler = "scheduled"
		}
		if status != nil && *status == "running" && row["enabled"] != true {
			scheduler = "draining"
		}
		if status != nil && *status == "unknown" {
			scheduler = "blocked_unknown"
		}
		out = map[string]any{"enabled": row["enabled"], "version": row["version"], "scheduler_state": scheduler,
			"execution_state": status, "active_run_id": runID, "lastmsg": row["lastmsg"], "next_fire_at": row["next_fire_at"]}
		return nil
	})
	if err == nil {
		respond(w, 200, out)
	}
	return err
}
