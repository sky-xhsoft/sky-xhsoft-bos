package app

// HTTP plumbing shared by every handler: response/JSON helpers and the route wrapper
// (timeout, session, CSRF, origin check, per-GET permission memo, error mapping).

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"

	"github.com/jackc/pgx/v5/pgconn"
	"xh-sky/server/internal/workflow"
)

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")
	a.mux.ServeHTTP(w, r)
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return fail(415, "请使用JSON请求")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		return fail(400, "请求JSON无效")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if e := dec.Decode(v); e != nil {
		return fail(400, "请求JSON无效")
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return fail(400, "仅允许一个JSON对象")
	}
	if source, ok := r.Context().Value(objectRequestKey{}).(*objectRequest); ok {
		source.Body = append(json.RawMessage(nil), raw...)
	}
	return nil
}

func current(r *http.Request) identity { return r.Context().Value(userKey).(identity) }

func (a *App) route(pattern string, auth bool, fn func(http.ResponseWriter, *http.Request) error) {
	a.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		timeout := 15 * time.Second
		if strings.HasPrefix(r.URL.Path, "/api/a/") || strings.HasPrefix(r.URL.Path, "/api/b/packages/") {
			timeout = 2 * time.Minute
		}
		upload := r.Method == "POST" && r.URL.Path == uploadPath
		if upload {
			timeout = time.Minute
		}
		if a.DB != nil {
			poll, cancel := context.WithTimeout(r.Context(), meta.PollTimeout)
			err := meta.Poll(poll, a.DB)
			cancel()
			if err != nil {
				log.Printf("metadata version check: %v", err)
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		r = r.WithContext(ctx)
		r = r.WithContext(context.WithValue(r.Context(), objectRequestKey{}, newObjectRequest(r)))
		ctx = r.Context()
		e := func() error {
			if auth {
				cookie, e := r.Cookie("xhsky_session")
				if e != nil {
					return fail(401, "请先登录")
				}
				var u identity
				e = a.db(ctx).QueryRow(ctx, sessionIdentitySQL, hash(cookie.Value)).Scan(&u.ID, &u.Username, &u.Name, &u.CSRF)
				if e != nil {
					return fail(401, "会话已失效，请重新登录")
				}
				if r.Method != "GET" && r.Header.Get("X-XHSKY-CSRF") != u.CSRF {
					return fail(403, "CSRF校验失败")
				}
				r = r.WithContext(context.WithValue(ctx, userKey, u))
				// Read an upload before the policy snapshot, never while holding its lock.
				if upload {
					if e = bufferUpload(w, r); e != nil {
						return e
					}
				}
			}
			if r.Method == "GET" {
				// P2: one GET reuses table decisions (load, secureModel and scope each asked).
				r = r.WithContext(context.WithValue(r.Context(), decisionMemoKey, &decisionMemo{m: map[string]security.Decision{}}))
			}
			if r.Method != "GET" {
				origin := r.Header.Get("Origin")
				if origin != "" && origin != "http://localhost:5180" && origin != "http://127.0.0.1:5180" && origin != os.Getenv("XHSKY_ORIGIN") {
					return fail(403, "请求来源无效")
				}
			}
			if auth {
				err := a.withSnapshot(w, r, fn)
				var validation *published.ValidationError
				if errors.As(err, &validation) {
					if auditErr := a.auditRejectedPublication(r, validation); auditErr != nil {
						return auditErr
					}
				}
				return err
			}
			return fn(w, r)
		}()
		if e != nil {
			writeRequestError(w, r, e)
		}
	})
}

func writeRequestError(w http.ResponseWriter, r *http.Request, e error) int {
	var script *managedaction.ScriptError
	errors.As(e, &script)
	if v := formrules.AsViolation(e); v != nil {
		message := v.Message
		if script != nil {
			message = script.WithMessage(message)
		}
		write(w, 422, map[string]any{"error": message, "fieldErrors": map[string]string{v.Field: v.Message}})
		return 422
	}
	status := 500
	message := "服务暂时不可用"
	var ae *apiError
	var pe *pgconn.PgError
	var extension interface{ StatusCode() int }
	var se *security.Error
	var de *workflow.Error
	if errors.As(e, &ae) {
		status, message = ae.status, ae.message
	} else if errors.As(e, &se) {
		status, message = se.Status, se.Message
	} else if errors.As(e, &de) {
		status, message = de.Status, de.Message
	} else if errors.As(e, &extension) {
		status, message = extension.StatusCode(), e.Error()
		if script != nil {
			message = script.Err.Error()
		}
	} else if errors.As(e, &pe) {
		switch pe.Code {
		case "ZB002":
			status, message = 422, pe.Message
		case "23503":
			status = 409
			message = "记录仍被引用或引用不存在，请先检查子表"
		case "23505":
			status = 409
			message = "记录已存在"
		case "23502":
			status = 422
			message = "必填字段为空或不可用"
		case "23514", "22001", "22P02", "22003", "22007", "22008":
			status = 422
			message = "字段类型或数值范围无效"
		}
	}
	if status == 500 {
		log.Printf("%s %s: %v", r.Method, r.URL.Path, e)
	}
	if script != nil {
		message = script.WithMessage(message)
	}
	response := map[string]any{"error": message}
	var validation *published.ValidationError
	if errors.As(e, &validation) {
		response["errors"] = validation.Issues
	}
	if de != nil && de.Field != "" {
		response["fieldErrors"] = map[string]string{de.Field: de.Message}
	}
	write(w, status, response)
	return status
}
func random() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}

func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
