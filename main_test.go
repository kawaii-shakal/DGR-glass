package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestProgress(t *testing.T) {
	for _, tc := range []struct {
		amount           string
		count, cap, left int64
	}{
		{"99,99", 0, 10000, 9999}, {"100", 1, 11000, 0}, {"210", 2, 12000, 0}, {"350.50", 3, 13000, 2050}, {"330", 3, 13000, 0},
	} {
		g := Goal{Start: 10000, Step: 1000}
		if err := g.add(cents(tc.amount), 0); err != nil || g.Done != tc.count || g.cap() != tc.cap || g.Balance != tc.left {
			t.Fatalf("%s: %+v %v", tc.amount, g, err)
		}
		if tc.count > 0 && (len(g.Shows) != 1 || g.Shows[0].Shots != tc.count) {
			t.Fatal(g.Shows)
		}
	}
}

func TestWidgetToken(t *testing.T) {
	for input, want := range map[string]string{
		" secret_1-2 ": "secret_1-2",
		"https://www.donationalerts.com/widget/alerts?group_id=1&token=key1": "key1",
		"https://donationalerts.ru/widget/alerts/?token=key2":                "key2",
		"https://other.example/widget/alerts?token=key":                      "",
		"https://donationalerts.com/widget/alerts":                           "",
		"invalid token": "",
		"":              "",
	} {
		if got := widgetToken(input); got != want {
			t.Errorf("%s: got %q", input, got)
		}
	}
}

func TestDonationAlerts(t *testing.T) {
	g := Goal{Start: 10000, Step: 1000, LastID: 1}
	for _, packet := range []string{
		`["donation",{"id":1,"amount":500,"currency":"RUB"}]`,
		`["donation",{"id":"0","amount":"100","currency":"RUB"}]`,
		`["donation",{"id":2,"_is_test_alert":"1","amount":100,"currency":"RUB"}]`,
		`["donation",{"id":2,"is_test_alert":true,"amount":100,"currency":"RUB"}]`,
		`["donation",{"id":2,"alert_type":2,"amount":100,"currency":"RUB"}]`,
		`["donation",{"id":2,"amount":100,"currency":"USD"}]`,
		`["donation",{"id":2,"amount":100,"currency":"RUB","is_shown":1}]`,
		`["donation",{"id":2,"amount":-100,"currency":"RUB"}]`,
		`["other",{"id":2,"amount":100,"currency":"RUB"}]`,
		`["donation", "bad JSON"]`,
	} {
		if _, changed := g.apply([]byte(packet)); changed || g.Balance != 0 || g.Done != 0 || g.LastID != 1 {
			t.Fatal(packet, g)
		}
	}
	for _, packet := range []string{
		`["donation",{"id":"3","alert_type":"1","amount":"40,00","currency":"RUB"}]`,
		`["donation","{\"id\":2,\"amount\":300,\"currency\":\"RUB\"}"]`,
		`["donation",{"id":5,"amount":120,"currency":"RUB"}]`,
	} {
		if _, changed := g.apply([]byte(packet)); !changed {
			t.Fatal(packet, g)
		}
	}
	if g.Done != 4 || g.Balance != 0 || g.LastID != 5 || len(g.Shows) != 2 || g.Shows[0].Shots != 3 || g.Shows[1].Cap != 13000 {
		t.Fatal(g)
	}
	g.expire(g.Shows[0].Until)
	if len(g.Shows) != 1 || g.Shows[0].Shots != 1 {
		t.Fatal(g)
	}
	g.expire(g.Shows[0].Until)
	if len(g.Shows) != 0 {
		t.Fatal(g)
	}
	req := httptest.NewRequest("POST", "/reset", strings.NewReader(url.Values{"start": {"50"}, "step": {"5"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if g.change("/reset", req) != nil || g.LastID != 5 || g.Done != 0 || g.cap() != 5000 || g.Step != 500 {
		t.Fatal(g)
	}
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	var restored Goal
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if _, changed := restored.apply([]byte(`["donation",{"id":3,"amount":40,"currency":"RUB"}]`)); changed {
		t.Fatal("donation counted again after reset and restart")
	}
}

func TestLocalWidget(t *testing.T) {
	path := t.TempDir() + "/goal.json"
	h := handler(path, Goal{Start: 10000, Step: 1000})
	for _, tc := range []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/theme.css", "", 200}, {"GET", "/web/", "", 200}, {"GET", "/web/panel.html", "", 200}, {"GET", "/web/overlay.js", "", 200},
		{"POST", "/donate", "amount=-5", 400}, {"POST", "/donate", "amount=350", 204}, {"GET", "/state", "", 200},
	} {
		req := httptest.NewRequest(tc.method, "http://127.0.0.1:18767"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code)
		}
		if tc.path == "/state" {
			var g Goal
			if json.Unmarshal(w.Body.Bytes(), &g) != nil || g.Done != 3 || g.Balance != 2000 {
				t.Fatal(w.Body)
			}
		}
	}
}

func TestSettingsPreserveProgress(t *testing.T) {
	path := t.TempDir() + "/goal.json"
	h := handler(path, Goal{Start: 10000, Step: 1000, Done: 1, Balance: 4000, LastID: 123})
	for _, tc := range []struct {
		body string
		code int
	}{
		{"start=150&step=25,50", 204},
		{"start=30&step=10", 400},
		{"start=10&step=0", 400},
	} {
		req := httptest.NewRequest("POST", "http://127.0.0.1:18767/settings", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var g Goal
	if json.Unmarshal(data, &g) != nil || g.cap() != 17550 || g.Balance != 4000 || g.Done != 1 || g.LastID != 123 {
		t.Fatal(string(data))
	}
	if g.add(13550, 0) != nil || g.cap() != 20100 || g.Balance != 0 {
		t.Fatal(g)
	}
}

func TestSocket(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.CloseNow()
		write := func(packet string) {
			if err := conn.Write(ctx, websocket.MessageText, []byte(packet)); err != nil {
				t.Error(err)
			}
		}
		expect := func(want string) {
			_, data, err := conn.Read(ctx)
			if err != nil || string(data) != want {
				t.Errorf("expected %q, got %q (%v)", want, data, err)
			}
		}
		write(`0{"pingInterval":1000,"pingTimeout":2000}`)
		write("40")
		expect(`42["add-user",{"token":"test-token"}]`)
		expect("2")
		write("3")
		write(`42["donation",{"id":7,"amount":350,"currency":"RUB"}]`)
		write("41")
	}))
	defer server.Close()
	g := Goal{Start: 10000, Step: 1000}
	listen(ctx, server.URL, "test-token", func(bool) {}, func(packet []byte) { g.apply(packet) })
	if g.Done != 3 || g.Balance != 2000 || g.LastID != 7 {
		t.Fatal(g)
	}
}

func TestSkinFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"back.svg", "mask.png", "fire-010.png", "fire-002.png", "private.token", "other.svg", "fire-001.js"} {
		if err := os.WriteFile(dir+"/"+name, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	serveSkin(mux, dir)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	if list := get("/skin").Body.String(); strings.TrimSpace(list) != `["back.svg","fire-002.png","fire-010.png","mask.png"]` {
		t.Fatal(list)
	}
	if get("/skin/private.token").Code != 404 || get("/skin/other.svg").Code != 404 {
		t.Fatal("unexpected file exposed")
	}
	w := get("/skin/back.svg")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Security-Policy") == "" || w.Body.String() != "back.svg" {
		t.Fatal(w)
	}
}
