package main

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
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

func TestDonationAlerts(t *testing.T) {
	g := Goal{Start: 10000, Step: 1000}
	var items []Donation
	err := json.Unmarshal([]byte(`[{"id":1,"name":"donation","amount":500,"currency":"RUB"},{"id":2,"name":"donation","amount":40,"currency":"RUB"},{"id":3,"name":"donation","amount":300,"currency":"RUB"},{"id":4,"name":"donation","amount":100,"currency":"USD"},{"id":5,"name":"donation","amount":120,"currency":"RUB"}]`), &items)
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range [][]Donation{items[:1], items, items} {
		if err := g.apply(batch); err != nil {
			t.Fatal(err)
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
	h := handler(path, Goal{Start: 10000, Step: 1000, Done: 1, Balance: 4000, Ready: true, LastID: 123})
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
	if json.Unmarshal(data, &g) != nil || g.cap() != 17550 || g.Balance != 4000 || g.Done != 1 || !g.Ready || g.LastID != 123 {
		t.Fatal(string(data))
	}
	if g.add(13550, 0) != nil || g.cap() != 20100 || g.Balance != 0 {
		t.Fatal(g)
	}
}
