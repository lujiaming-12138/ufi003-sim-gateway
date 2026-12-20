package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	_ "modernc.org/sqlite"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const origin = "https://127.0.0.1:7577"

// Web is optional. The hub itself must use the pinned local HTTPS endpoint.
func validWeb(raw string) bool {
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil &&
		u.Path == "" && !strings.ContainsAny(raw, "?#") && !u.ForceQuery
}

type config struct {
	Username, Password, Line string
	Web                      string `json:"web"`
	ShowNumber               bool   `json:"show_number"`
	ShowBody                 bool   `json:"show_body"`
}
type app struct {
	mode, state, key string
	cfg              config
	hub, notify      *http.Client
	db               *sql.DB
	needLogin        bool
}
type deadlineConn struct{ net.Conn }

func (c deadlineConn) Read(b []byte) (int, error) {
	c.SetReadDeadline(time.Now().Add(46 * time.Second))
	return c.Conn.Read(b)
}
func denyRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

var invalid = errors.New("invalid response")

func newApp(mode, dir, state string) (*app, error) {
	if mode != "health" && mode != "sms" && mode != "calls" {
		return nil, invalid
	}
	if dir == "" || state == "" {
		return nil, invalid
	}
	c, e := os.ReadFile(filepath.Join(dir, "config"))
	if e != nil {
		return nil, e
	}
	a := &app{mode: mode, state: state, needLogin: true}
	if json.Unmarshal(c, &a.cfg) != nil || a.cfg.Username == "" || a.cfg.Password == "" {
		return nil, invalid
	}
	pem, e := os.ReadFile(filepath.Join(dir, "ca.pem"))
	pool := x509.NewCertPool()
	if e != nil || !pool.AppendCertsFromPEM(pem) {
		return nil, invalid
	}
	jar, _ := cookiejar.New(nil)
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 6 * time.Second, ResponseHeaderTimeout: 10 * time.Second, IdleConnTimeout: 75 * time.Second}
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "127.0.0.1:7577" {
			return nil, invalid
		}
		c, e := dialer.DialContext(ctx, network, address)
		if e != nil {
			return nil, e
		}
		return deadlineConn{c}, nil
	}
	a.hub = &http.Client{Transport: tr, Jar: jar, CheckRedirect: denyRedirect}
	if mode != "health" {
		if strings.TrimSpace(a.cfg.Line) == "" || !validWeb(a.cfg.Web) {
			return nil, invalid
		}
		k, e := os.ReadFile(filepath.Join(dir, "key"))
		if e != nil {
			return nil, e
		}
		a.key = strings.TrimSpace(string(k))
		if a.key == "" {
			return nil, invalid
		}
		budget := 14 * time.Second
		name, days := "sent.db", 14
		if mode == "calls" {
			name, days = "calls.db", 7
			budget = 9 * time.Second
		}
		a.notify = &http.Client{CheckRedirect: denyRedirect, Timeout: budget, Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}}
		a.db, e = openDB(filepath.Join(state, name), days)
		if e != nil {
			return nil, e
		}
	}
	return a, nil
}
func openDB(path string, days int) (*sql.DB, error) {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	if _, e = db.Exec("CREATE TABLE IF NOT EXISTS sent (k TEXT PRIMARY KEY,t INTEGER NOT NULL)"); e == nil {
		_, e = db.Exec("DELETE FROM sent WHERE t < ?", time.Now().Unix()-int64(days)*86400)
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	return db, nil
}
func (a *app) request(path string, payload any) (*http.Response, error) {
	method := "GET"
	var body io.Reader
	if payload != nil {
		method = "POST"
		b, e := json.Marshal(payload)
		if e != nil {
			return nil, e
		}
		body = bytes.NewReader(b)
	}
	r, e := http.NewRequest(method, origin+path, body)
	if e != nil {
		return nil, e
	}
	r.Header.Set("Origin", origin)
	r.Header.Set("Referer", origin+"/")
	if payload != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, e := a.hub.Do(r)
	if e == nil && res.StatusCode == 401 {
		a.needLogin = true
	}
	return res, e
}
func (a *app) getJSON(path string, dest any) error {
	r, e := a.request(path, nil)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return invalid
	}
	return json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(dest)
}

// Use this service's own private cache, bound to the same origin and account.
func (a *app) login() error {
	if !a.needLogin {
		return nil
	}
	u, _ := url.Parse(origin)
	dir := filepath.Join(a.state, "session")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	inf, e := os.Lstat(dir)
	if e != nil || !inf.IsDir() || inf.Mode().Perm()&0077 != 0 {
		return invalid
	}
	path := filepath.Join(dir, "hub-session.json")
	names := []string{"modemdeck_session", "modemdeck_csrf"}
	saved := map[string]string{}
	if b, e := os.ReadFile(path); e == nil && json.Unmarshal(b, &saved) == nil && saved["origin"] == origin && saved["user"] == a.cfg.Username && saved[names[0]] != "" && saved[names[1]] != "" {
		for _, n := range names {
			a.hub.Jar.SetCookies(u, []*http.Cookie{{Name: n, Value: saved[n], Secure: true, Path: "/"}})
		}
		r, e := a.request("/api/v1/session", nil)
		if e != nil {
			return e
		}
		var v struct{ Authenticated bool }
		e = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&v)
		r.Body.Close()
		if r.StatusCode == 200 && e == nil && v.Authenticated {
			a.needLogin = false
			return nil
		}
		if r.StatusCode != 401 && (r.StatusCode != 200 || e != nil) {
			return invalid
		}
	}
	a.hub.Jar, _ = cookiejar.New(nil)
	r, e := a.request("/api/v1/session", map[string]string{"username": a.cfg.Username, "password": a.cfg.Password})
	if e != nil {
		return e
	}
	defer r.Body.Close()
	var v struct{ Authenticated bool }
	if r.StatusCode != 200 || json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&v) != nil || !v.Authenticated {
		return invalid
	}
	next := map[string]string{"user": a.cfg.Username, "origin": origin}
	for _, c := range a.hub.Jar.Cookies(u) {
		if c.Name == names[0] || c.Name == names[1] {
			next[c.Name] = c.Value
		}
	}
	if next[names[0]] == "" || next[names[1]] == "" {
		return invalid
	}
	f, e := os.CreateTemp(dir, ".login-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(next)
	ce := f.Close()
	if e != nil || ce != nil {
		return invalid
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	a.needLogin = false
	return nil
}

type node struct {
	Online              bool
	Sim                 string `json:"sim_state"`
	Registration, Volte string
	SMS                 bool `json:"sms_capable"`
	Control             bool `json:"voice_control"`
	Audio               bool `json:"voice_audio"`
}

func (a *app) check() string {
	var nodes struct{ Nodes []node }
	if a.login() != nil || a.getJSON("/api/v1/nodes", &nodes) != nil {
		return "CHECK_FAILED"
	}
	if len(nodes.Nodes) == 0 {
		return "NO_NODE"
	}
	if len(nodes.Nodes) != 1 {
		return "AMBIGUOUS"
	}
	n := nodes.Nodes[0]
	switch {
	case !n.Online:
		return "OFFLINE"
	case n.Registration == "searching":
		return "SEARCHING"
	case n.Sim != "ready":
		return "SIM_NOT_READY"
	case n.Registration != "registered":
		return "NOT_REGISTERED"
	case !n.SMS:
		return "NO_SMS"
	case n.Volte != "yes":
		return "NO_VOLTE"
	case !n.Control || !n.Audio:
		return "AUDIO_OR_CONTROL"
	}
	var b struct{ Lines []json.RawMessage }
	if a.getJSON("/api/v1/bootstrap", &b) != nil {
		return "API_ERROR"
	}
	if len(b.Lines) == 0 {
		return "NO_LINE"
	}
	return "READY"
}
func (a *app) monitor() {
	var since, beat, bad time.Time
	last := "INIT"
	sustained := false
	for {
		status := a.check()
		now := time.Now()
		if status != last {
			if since.IsZero() {
				since = now
			}
			fmt.Println("state", status, "previous", last, "previous_seconds", int(now.Sub(since).Seconds()))
			last, since, beat = status, now, now
		} else if now.Sub(beat) >= 15*time.Minute {
			fmt.Println("heartbeat", status, "seconds", int(now.Sub(since).Seconds()))
			beat = now
		}
		if status == "READY" {
			if !bad.IsZero() {
				fmt.Println("recovered unavailable_seconds", int(now.Sub(bad).Seconds()))
			}
			bad = time.Time{}
			sustained = false
		} else {
			if bad.IsZero() {
				bad = now
			}
			if !sustained && now.Sub(bad) >= 3*time.Minute {
				fmt.Println("sustained", status, "unavailable_seconds", int(now.Sub(bad).Seconds()))
				sustained = true
			}
		}
		time.Sleep(30 * time.Second)
	}
}

type alert struct {
	id     string
	fields map[string]any
}

// Use only the caller ID supplied with this ring. Never substitute a line ID.
func callerLabel(number string) string {
	number = strings.TrimSpace(number)
	if len(number) > 48 {
		return "未知号码"
	}
	digits := 0
	for i, c := range number {
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c == '+' && i == 0:
		case strings.ContainsRune(" -()#*", c):
		default:
			return "未知号码"
		}
	}
	if digits == 0 {
		return "未知号码"
	}
	return number
}

func (a *app) alerts(event string, data []byte) []alert {
	if a.mode == "sms" && event == "sms" {
		var s struct {
			Line          string `json:"line_id"`
			ID            string `json:"message_id"`
			Peer, Content string
		}
		if json.Unmarshal(data, &s) != nil || s.Line != a.cfg.Line || s.ID == "" || s.Content == "" {
			return nil
		}
		title, body := "移动卡短信", "收到一条新短信"
		if a.cfg.ShowNumber {
			title += " · " + callerLabel(s.Peer)
		}
		if a.cfg.ShowBody {
			body = s.Content
		}
		m := map[string]any{"title": title, "body": body, "group": "UFI003", "ttl": 600}
		if a.cfg.Web != "" {
			m["url"] = a.cfg.Web + "/messages"
		}
		return []alert{{s.ID, m}}
	}
	if a.mode != "calls" || event != "state" {
		return nil
	}
	var state struct {
		Calls struct {
			Calls []struct {
				Line                 string `json:"line_id"`
				RemoteNumber         string `json:"remote_number"`
				ID, Direction, Phase string
			}
		}
	}
	if json.Unmarshal(data, &state) != nil {
		return nil
	}
	var out []alert
	for _, c := range state.Calls.Calls {
		if c.Line == a.cfg.Line && c.ID != "" && c.Direction == "incoming" && c.Phase == "ringing" {
			title := "移动卡来电"
			if a.cfg.ShowNumber {
				title += " · " + callerLabel(c.RemoteNumber)
			}
			m := map[string]any{"title": title, "body": "线路正在响铃", "group": "UFI003-calls", "ttl": 30}
			if a.cfg.Web != "" {
				m["url"] = a.cfg.Web + "/calls"
				m["body"] = "轻点打开通话页接听。"
			}
			out = append(out, alert{c.ID, m})
		}
	}
	return out
}
func (a *app) send(x alert) bool {
	x.fields["device_key"] = a.key
	b, e := json.Marshal(x.fields)
	if e != nil {
		return false
	}
	r, e := a.notify.Post("https://api.day.app/push", "application/json", bytes.NewReader(b))
	if e != nil {
		return false
	}
	defer r.Body.Close()
	var v struct{ Code int }
	return r.StatusCode == 200 && json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&v) == nil && v.Code == 200
}
func (a *app) deliver(x alert, send func(alert) bool) error {
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(x.id)))
	var one int
	err := a.db.QueryRow("SELECT 1 FROM sent WHERE k=?", id).Scan(&one)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}
	delays := []int{0}
	if a.mode == "sms" {
		delays = []int{0, 1, 3, 7}
	}
	for _, delay := range delays {
		time.Sleep(time.Duration(delay) * time.Second)
		if send(x) {
			_, e := a.db.Exec("INSERT OR IGNORE INTO sent(k,t) VALUES(?,?)", id, time.Now().Unix())
			return e
		}
	}
	return invalid
}
func events(reader io.Reader, fn func(string, []byte)) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	var name string
	var data []byte
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			if len(data) > 0 {
				fn(name, data)
			}
			name = ""
			data = nil
			continue
		}
		tag, v, ok := bytes.Cut(line, []byte(":"))
		if !ok {
			continue
		}
		v = bytes.TrimPrefix(v, []byte(" "))
		switch string(tag) {
		case "event":
			name = string(v)
		case "data":
			if len(data)+len(v) > 4<<20 {
				return invalid
			}
			if len(data) > 0 {
				data = append(data, '\n')
			}
			data = append(data, v...)
		}
	}
	return scanner.Err()
}
func (a *app) listen() error {
	if a.login() != nil {
		return invalid
	}
	path := "/api/v1/messages/events"
	if a.mode == "calls" {
		path = "/api/v1/runtime/events"
	}
	r, e := a.request(path, nil)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/event-stream") {
		return invalid
	}
	fmt.Println("stream ready", a.mode)
	var seen bool
	return events(r.Body, func(k string, b []byte) {
		if !seen && k == "state" && a.mode == "calls" {
			var v map[string]json.RawMessage
			if json.Unmarshal(b, &v) == nil && v["calls"] != nil {
				fmt.Println("call state received")
				seen = true
			}
		}
		for _, x := range a.alerts(k, b) {
			if e := a.deliver(x, a.send); e != nil {
				fmt.Println("alert delivery failed", a.mode)
			}
		}
	})
}
func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: ufi-notify health|sms|calls")
		os.Exit(2)
	}
	a, e := newApp(os.Args[1], os.Getenv("CREDENTIALS_DIRECTORY"), os.Getenv("STATE_DIRECTORY"))
	if e != nil {
		fmt.Println("configuration unavailable")
		os.Exit(1)
	}
	if a.mode == "health" {
		a.monitor()
		return
	}
	defer a.db.Close()
	for {
		start := time.Now()
		a.listen()
		fmt.Println("stream reconnect", a.mode)
		if time.Since(start) < 30*time.Second {
			time.Sleep(25 * time.Second)
		} else {
			time.Sleep(2 * time.Second)
		}
	}
}
