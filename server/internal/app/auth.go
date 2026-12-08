package app

// Login and logout.

import (
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("constant-invalid-password"), bcrypt.DefaultCost)

func (a *App) login(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if e := decode(w, r, &body); e != nil {
		return e
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	a.mu.Lock()
	entry := a.attempts[ip]
	if time.Now().After(entry.until) {
		entry = attempt{until: time.Now().Add(5 * time.Minute)}
	}
	entry.count++
	a.attempts[ip] = entry
	// Bound memory without retaining request data or credentials.
	if len(a.attempts) > 1000 {
		for k, v := range a.attempts {
			if time.Now().After(v.until) {
				delete(a.attempts, k)
			}
		}
	}
	a.mu.Unlock()
	if entry.count > 30 {
		return fail(429, "尝试次数过多，请稍后重试")
	}
	var u identity
	var password string
	// TRI_USERS_BI (Z, 0802) stores names in lower case and the original login lower-cased the
	// input before checking, so the comparison uses the lower-cased name.
	const statement = `select id,username,display_name,password_hash
	from xhsky_user
	where username=lower($1)
	and isactive`
	e := a.db(r.Context()).QueryRow(r.Context(), statement, body.Username).Scan(&u.ID, &u.Username, &u.Name, &password)
	if e != nil {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(body.Password))
		return fail(401, "用户名或密码错误")
	}
	if bcrypt.CompareHashAndPassword([]byte(password), []byte(body.Password)) != nil {
		return fail(401, "用户名或密码错误")
	}
	// Refund only this successful attempt. Earlier failures and concurrent
	// attempts from this IP still count toward the unchanged failure limit.
	a.mu.Lock()
	latest := a.attempts[ip]
	if latest.until.Equal(entry.until) {
		latest.count--
		if latest.count == 0 {
			delete(a.attempts, ip)
		} else {
			a.attempts[ip] = latest
		}
	}
	a.mu.Unlock()
	token := random()
	u.CSRF = random()
	var sourceIP *netip.Addr
	if addr, err := netip.ParseAddr(ip); err == nil {
		addr = addr.WithZone("").Unmap()
		sourceIP = &addr
	}
	terminal := []rune(strings.ToValidUTF8(r.UserAgent(), "�"))
	if len(terminal) > 256 {
		terminal = terminal[:256]
	}
	if _, e = a.db(r.Context()).Exec(r.Context(), createSessionSQL, hash(token), u.ID, u.CSRF, sourceIP, string(terminal)); e != nil {
		return e
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "xhsky_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   os.Getenv("XHSKY_COOKIE_SECURE") == "true",
		SameSite: http.SameSiteStrictMode,
		MaxAge:   8 * 3600,
	})
	return a.writeSession(w, r, u)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) error {
	c, _ := r.Cookie("xhsky_session")
	if _, e := a.db(r.Context()).Exec(r.Context(), "delete from xhsky_session where token_hash=$1", hash(c.Value)); e != nil {
		return e
	}
	http.SetCookie(w, &http.Cookie{Name: "xhsky_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	write(w, 200, map[string]bool{"ok": true})
	return nil
}
