package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"
)

var secret = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,256}$`)

func widgetToken(input string) string {
	key := strings.TrimSpace(input)
	if u, err := url.Parse(key); err == nil && u.Scheme == "https" && u.User == nil {
		switch strings.TrimPrefix(u.Host, "www.") {
		case "donationalerts.com", "donationalerts.ru":
			if strings.TrimSuffix(u.Path, "/") == "/widget/alerts" {
				key = u.Query().Get("token")
			}
		}
	}
	if !secret.MatchString(key) {
		return ""
	}
	return key
}

type Donation struct {
	ID        json.Number     `json:"id"`
	AlertType json.Number     `json:"alert_type"`
	Amount    json.RawMessage `json:"amount"`
	Currency  string          `json:"currency"`
	Test      any             `json:"_is_test_alert"`
	TestAlert any             `json:"is_test_alert"`
	IsTest    any             `json:"is_test"`
	Shown     any             `json:"is_shown"`
}

func flagged(value any) bool {
	switch value {
	case true, float64(1), "1", "true":
		return true
	}
	return false
}

func (g *Goal) apply(data []byte) (string, bool) {
	// Socket.IO sends the alert as either an object or a JSON string.
	var fields []json.RawMessage
	var event string
	if json.Unmarshal(data, &fields) != nil || len(fields) < 2 || json.Unmarshal(fields[0], &event) != nil || event != "donation" {
		return "", false
	}
	payload := fields[1]
	if payload[0] == '"' {
		var encoded string
		if json.Unmarshal(payload, &encoded) != nil {
			return "", false
		}
		payload = []byte(encoded)
	}
	var d Donation
	if json.Unmarshal(payload, &d) != nil {
		return "Ошибка формата алерта", false
	}
	if d.AlertType != "" && d.AlertType != "1" {
		return "", false
	}
	if d.ID == "0" || flagged(d.Test) || flagged(d.TestAlert) || flagged(d.IsTest) {
		return "Тестовый алерт получен · сумма не зачислена", false
	}
	id, err := d.ID.Int64()
	if err != nil || id < 1 || d.Currency != "RUB" || flagged(d.Shown) || id == g.LastID || slices.Contains(g.RecentIDs, id) {
		return "", false
	}
	amount := strings.Trim(string(d.Amount), `"`)
	amount = strings.ReplaceAll(amount, " ", "")
	if err := g.add(cents(amount), time.Now().UnixMilli()); err != nil {
		return "Ошибка суммы доната", false
	}
	// shortcut: keep 256 IDs for out-of-order alerts, use a ledger if older events can replay.
	if g.LastID > 0 {
		g.RecentIDs = append(g.RecentIDs, g.LastID)
	}
	if len(g.RecentIDs) > 255 {
		g.RecentIDs = g.RecentIDs[1:]
	}
	g.LastID = id
	return "Донат получен · RUB", true
}

func watch(ctx context.Context, endpoint, token string, online func(bool), event func([]byte)) {
	delay := 5 * time.Second
	for ctx.Err() == nil {
		start := time.Now()
		listen(ctx, endpoint, token, online, event)
		if time.Since(start) > time.Minute {
			delay = 5 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
			delay = min(2*delay, time.Minute)
		}
	}
}

func listen(ctx context.Context, endpoint, token string, online func(bool), event func([]byte)) {
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	conn, _, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(256 << 10)
	read := func(timeout time.Duration) (string, error) {
		deadline, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		_, data, err := conn.Read(deadline)
		return string(data), err
	}
	var hello struct{ PingInterval, PingTimeout int }
	open, err := read(10 * time.Second)
	if err != nil || !strings.HasPrefix(open, "0") || json.Unmarshal([]byte(open[1:]), &hello) != nil ||
		hello.PingInterval < 1000 || hello.PingInterval > 120000 || hello.PingTimeout < 1 || hello.PingTimeout > 120000 {
		return
	}
	if packet, err := read(10 * time.Second); err != nil || packet != "40" {
		return
	}
	auth, _ := json.Marshal([]any{"add-user", map[string]string{"token": token}})
	if conn.Write(ctx, websocket.MessageText, append([]byte("42"), auth...)) != nil {
		return
	}
	online(true)
	defer online(false)
	// Engine.IO 3 expects the client to initiate heartbeats.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		ticker := time.NewTicker(time.Duration(hello.PingInterval) * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if conn.Write(ctx, websocket.MessageText, []byte("2")) != nil {
					cancel()
					return
				}
			}
		}
	}()
	for {
		packet, err := read(time.Duration(hello.PingInterval+hello.PingTimeout) * time.Millisecond)
		if err != nil || packet == "1" || packet == "41" || strings.HasPrefix(packet, "44") {
			return
		}
		if strings.HasPrefix(packet, "42") {
			event([]byte(packet[2:]))
		}
	}
}
