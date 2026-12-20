package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSSE(t *testing.T) {
	a := app{cfg: config{Line: "test", ShowBody: true}, mode: "sms", state: t.TempDir()}
	var hits int
	err := events(strings.NewReader(":hi\r\n\r\nevent: sms\r\ndata: {\"line_id\":\"test\",\r\ndata: \"message_id\":\"m\",\"peer\":\"10086\",\"content\":\" 测试\\n消息 \"}\r\n\r\n"), func(k string, b []byte) {
		x := a.alerts(k, b)
		if len(x) != 1 || x[0].fields["body"] != " 测试\n消息 " || x[0].fields["ttl"] != 600 {
			t.Fatal("SMS fields")
		}
		hits++
	})
	if err != nil || hits != 1 {
		t.Fatal("event count")
	}
}
func TestIgnore(t *testing.T) {
	a := app{cfg: config{Line: "test", ShowBody: true}, mode: "sms"}
	for _, s := range []string{`{"line_id":"another","message_id":"m","content":"a"}`, `{"line_id":"test","content":"a"}`, `{"line_id":"test","message_id":"m"}`, "bad"} {
		if len(a.alerts("sms", []byte(s))) != 0 {
			t.Fatal("unexpected alert")
		}
	}
}
func TestCalls(t *testing.T) {
	a := app{cfg: config{Line: "test", ShowBody: true}, mode: "calls"}
	for _, v := range []struct {
		line, phase, dir string
		count            int
	}{{"test", "ringing", "incoming", 1}, {"another", "ringing", "incoming", 0}, {"test", "ended", "incoming", 0}, {"test", "ringing", "outgoing", 0}} {
		b := fmt.Sprintf(`{"calls":{"calls":[{"id":"one","line_id":%q,"direction":%q,"phase":%q}]}}`, v.line, v.dir, v.phase)
		x := a.alerts("state", []byte(b))
		if len(x) != v.count {
			t.Fatal("call filter")
		}
		if len(x) > 0 && x[0].fields["ttl"] != 30 {
			t.Fatal("ttl")
		}
	}
}
func TestPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sent.db")
	hits := 0
	for i := 0; i < 2; i++ {
		db, e := openDB(path, 14)
		if e != nil {
			t.Fatal(e)
		}
		a := app{db: db, mode: "sms"}
		e = a.deliver(alert{id: "one"}, func(alert) bool { hits++; return true })
		db.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	if hits != 1 {
		t.Fatal(hits)
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func reply(v string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(v)), Header: http.Header{}}
}
func TestHealth(t *testing.T) {
	a := app{hub: &http.Client{}}
	for _, v := range []struct{ nodes, lines, expected string }{
		{"[]", "[]", "NO_NODE"}, {`[{}]`, "[]", "OFFLINE"},
		{`[{"online":true,"registration":"searching"}]`, "[]", "SEARCHING"},
		{`[{"online":true,"registration":"registered","sim_state":"ready","sms_capable":true,"volte":"yes","voice_audio":true,"voice_control":true}]`, "[]", "NO_LINE"},
		{`[{"online":true,"registration":"registered","sim_state":"ready","sms_capable":true,"volte":"yes","voice_audio":true,"voice_control":true}]`, "[{}]", "READY"}} {
		a.hub.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/api/v1/nodes" {
				return reply(`{"nodes":` + v.nodes + `}`), nil
			}
			return reply(`{"lines":` + v.lines + `}`), nil
		})
		if a.check() != v.expected {
			t.Fatal(v.expected)
		}
	}
}
func TestClient(t *testing.T) {
	dir := t.TempDir()
	logins := 0
	for i := 0; i < 2; i++ {
		jar, _ := cookiejar.New(nil)
		a := app{cfg: config{Username: "fixture", Password: "sample"}, needLogin: true, state: dir, hub: &http.Client{Jar: jar}}
		a.hub.Transport = transport(func(r *http.Request) (*http.Response, error) {
			v := reply(`{"authenticated":true}`)
			if r.Method == "POST" {
				logins++
				for _, n := range []string{"modemdeck_session", "modemdeck_csrf"} {
					v.Header.Add("Set-Cookie", n+"=fixture; Secure; Path=/")
				}
			} else if len(r.Cookies()) != 2 {
				t.Fatal("cache not loaded")
			}
			return v, nil
		})
		if a.login() != nil {
			t.Fatal("login")
		}
	}
	if logins != 1 {
		t.Fatal("login churn")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "session/hub-session.json"))
	if strings.Contains(string(b), "sample") {
		t.Fatal("sensitive cache")
	}
}
func TestBarkMock(t *testing.T) {
	a := app{key: "fixture", notify: &http.Client{Timeout: time.Second}}
	a.notify.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://api.day.app/push" || len(r.Cookies()) > 0 {
			t.Fatal("origin")
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["device_key"] != "fixture" {
			t.Fatal("payload")
		}
		return reply(`{"code":200}`), nil
	})
	if !a.send(alert{fields: map[string]any{"title": "test"}}) {
		t.Fatal("mock send")
	}
}

func TestCallerTitle(t *testing.T) {
	a := app{cfg: config{Line: "test", ShowNumber: true, Web: "https://gateway.example"}, mode: "calls"}
	for _, tc := range []struct{ raw, want string }{
		{"  +1 202-555-0147  ", "+1 202-555-0147"}, {"10086", "10086"},
		{"020-0000", "020-0000"}, {"", "未知号码"}, {"anonymous", "未知号码"},
		{"private", "未知号码"}, {"--", "未知号码"}, {"123\n456", "未知号码"},
	} {
		data := fmt.Sprintf(`{"calls":{"calls":[{"line_id":"test","id":"ring-1","remote_number":%q,"direction":"incoming","phase":"ringing"}]}}`, tc.raw)
		x := a.alerts("state", []byte(data))
		if len(x) != 1 || x[0].id != "ring-1" || x[0].fields["title"] != "移动卡来电 · "+tc.want || x[0].fields["url"] != a.cfg.Web+"/calls" || x[0].fields["ttl"] != 30 || x[0].fields["group"] != "UFI003-calls" {
			t.Fatal("caller title or routing")
		}
	}
}

func TestPrivateDefaults(t *testing.T) {
	a := app{cfg: config{Line: "test"}, mode: "sms"}
	for _, v := range []struct{ mode, event, data string }{
		{"sms", "sms", `{"line_id":"test","message_id":"a","peer":"1234","content":"fixture-body"}`},
		{"calls", "state", `{"calls":{"calls":[{"line_id":"test","id":"a","remote_number":"1234","direction":"incoming","phase":"ringing"}]}}`},
	} {
		a.mode = v.mode
		x := a.alerts(v.event, []byte(v.data))
		if len(x) != 1 {
			t.Fatal("expected one alert")
		}
		payload, _ := json.Marshal(x[0].fields)
		if x[0].fields["url"] != nil || strings.Contains(string(payload), "1234") || strings.Contains(string(payload), "fixture-body") {
			t.Fatal("private data in default notification")
		}
	}
}
func TestWebOrigin(t *testing.T) {
	for _, s := range []string{"", "https://gateway.example", "https://gateway.example:8443"} {
		if !validWeb(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"http://gateway.example", "https://user@gateway.example", "https://gateway.example/p", "https://gateway.example?key=test", "https://gateway.example#fragment", "https://"} {
		if validWeb(s) {
			t.Fatal(s)
		}
	}
}
