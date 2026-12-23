package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var pages embed.FS

type Goal struct {
	Start, Step, Balance, Done int64
	LastID                     int64
	RecentIDs                  []int64
	Shows                      []Show
}

type Show struct{ Cap, Shots, Until int64 }

func (g *Goal) expire(now int64) {
	for len(g.Shows) > 0 && g.Shows[0].Until <= now {
		g.Shows = g.Shows[1:]
	}
}

func (g *Goal) add(value, now int64) error {
	if value <= 0 {
		return errors.New("Проверьте сумму доната")
	}
	g.Balance += value
	before := g.Done
	cap := g.cap()
	for g.Balance >= g.cap() {
		g.Balance -= g.cap()
		g.Done++
	}
	g.expire(now)
	if g.Done > before {
		if n := len(g.Shows); n > 0 {
			now = g.Shows[n-1].Until
		}
		g.Shows = append(g.Shows, Show{cap, g.Done - before, now + 5000})
	}
	return nil
}

func (g Goal) cap() int64 { return g.Start + g.Done*g.Step }

var money = regexp.MustCompile(`^[0-9]{1,9}([.,][0-9]{1,2})?$`)

func cents(s string) int64 {
	if !money.MatchString(s) {
		return -1
	}
	whole, frac, _ := strings.Cut(strings.ReplaceAll(s, ",", "."), ".")
	a, _ := strconv.ParseInt(whole, 10, 64)
	b, _ := strconv.ParseInt((frac + "00")[:2], 10, 64)
	return a*100 + b
}

func (g *Goal) change(action string, r *http.Request) error {
	switch action {
	case "/donate":
		return g.add(cents(r.PostFormValue("amount")), time.Now().UnixMilli())
	case "/reset", "/settings":
		start, step := cents(r.PostFormValue("start")), cents(r.PostFormValue("step"))
		if start < 1 || step < 1 {
			return errors.New("Цель и шаг должны быть положительными")
		}
		if action == "/reset" {
			*g = Goal{Start: start, Step: step, LastID: g.LastID, RecentIDs: g.RecentIDs}
			return nil
		}
		g.expire(time.Now().UnixMilli())
		if len(g.Shows) > 0 {
			return errors.New("Дождитесь окончания анимации и сохраните ещё раз")
		}
		if start+g.Done*step <= g.Balance {
			return errors.New("Новая цена текущей рюмки должна быть выше уже собранной суммы")
		}
		g.Start, g.Step = start, step
	default:
		return errors.New("Неизвестная команда")
	}
	return nil
}

func save(path string, g Goal) error {
	data, err := json.Marshal(g)
	if err != nil {
		return err
	}
	return writeFile(path, data)
}

func writeFile(path string, data []byte) error {
	defer os.Remove(path + ".tmp")
	if err := os.WriteFile(path+".tmp", data, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func serveSkin(mux *http.ServeMux, dir string) {
	allowed := regexp.MustCompile(`^((back|front|mask)\.(png|svg)|fire-[0-9]{3}\.png)$`)
	files := []string{}
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		log.Print(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !allowed.MatchString(name) {
			continue
		}
		files = append(files, name)
		mux.HandleFunc("GET /skin/"+name, func(w http.ResponseWriter, r *http.Request) {
			f, err := os.OpenInRoot(dir, name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer f.Close()
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			http.ServeContent(w, r, name, time.Time{}, f)
		})
	}
	mux.HandleFunc("GET /skin", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(files)
	})
}

func handler(path string, g Goal) http.Handler {
	var mu sync.Mutex
	const disconnected = "DonationAlerts не подключён"
	status := disconnected
	tokenPath := path + ".widget.token"
	var stop context.CancelFunc
	connect := func(key string) {
		if stop != nil {
			stop()
			stop = nil
		}
		if key == "" {
			status = disconnected
			return
		}
		status = "Подключение к DonationAlerts…"
		ctx, cancel := context.WithCancel(context.Background())
		stop = cancel
		active := 0
		online := func(up bool) {
			mu.Lock()
			defer mu.Unlock()
			if ctx.Err() != nil {
				return
			}
			if up {
				active++
				if active == 1 {
					status = "DonationAlerts · ожидаем алерт для проверки токена"
				}
			} else {
				active--
				if active == 0 {
					status = "Связь потеряна · переподключение…"
				}
			}
		}
		event := func(data []byte) {
			mu.Lock()
			defer mu.Unlock()
			if ctx.Err() != nil {
				return
			}
			next := g
			message, changed := next.apply(data)
			if changed {
				if err := save(path, next); err != nil {
					log.Print(err)
					status = "Не удалось сохранить донат · проверьте сумму вручную"
					return
				}
				g = next
			}
			if message != "" {
				status = "DonationAlerts · " + message
			}
		}
		for i := 1; i <= 12; i++ {
			endpoint := fmt.Sprintf("wss://socket%d.donationalerts.com/socket.io/?EIO=3&transport=websocket", i)
			go watch(ctx, endpoint, key, online, event)
		}
	}
	if raw, err := os.ReadFile(tokenPath); err == nil {
		if key := widgetToken(string(raw)); key != "" {
			connect(key)
		} else {
			status = "Проверьте токен виджета"
		}
	} else if !os.IsNotExist(err) {
		status = "Ошибка чтения токена виджета"
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(pages))
	exe, _ := os.Executable()
	serveSkin(mux, filepath.Join(filepath.Dir(exe), "skin"))
	started := time.Now().UnixMilli()
	mux.HandleFunc("GET /theme.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		data, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "theme.css"))
		if err != nil && !os.IsNotExist(err) {
			http.Error(w, "Cannot read theme.css", 500)
			return
		}
		w.Write(data)
	})
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		g.expire(time.Now().UnixMilli())
		json.NewEncoder(w).Encode(struct {
			Goal
			Status  string
			Started int64
		}{g, status, started})
	})
	mux.HandleFunc("POST /", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Ошибка формы", 400)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/widget":
			key := widgetToken(r.PostFormValue("token"))
			if key == "" {
				http.Error(w, "Введите токен или ссылку на виджет оповещений DonationAlerts", 400)
				return
			}
			if err := writeFile(tokenPath, []byte(key)); err != nil {
				http.Error(w, "Ошибка сохранения токена", 500)
				return
			}
			connect(key)
			w.WriteHeader(204)
			return
		case "/disconnect":
			if err := os.Remove(tokenPath); err != nil && !os.IsNotExist(err) {
				http.Error(w, "Ошибка удаления токена", 500)
				return
			}
			connect("")
			w.WriteHeader(204)
			return
		}
		next := g
		if err := next.change(r.URL.Path, r); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := save(path, next); err != nil {
			log.Print(err)
			http.Error(w, "Не удалось сохранить прогресс", 500)
			return
		}
		g = next
		w.WriteHeader(204)
	})
	safe := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "127.0.0.1:18767" {
			http.Error(w, "Invalid host", 403)
			return
		}
		safe.ServeHTTP(w, r)
	})
}

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	path := filepath.Join(dir, "dgr-glass.json")
	g := Goal{Start: 10000, Step: 1000}
	data, err := os.ReadFile(path)
	if err == nil {
		g = Goal{}
		if json.Unmarshal(data, &g) != nil || g.Start <= 0 || g.Step <= 0 || g.Done < 0 || g.Balance < 0 || g.Balance >= g.cap() {
			log.Fatal("Ошибка данных в ", path)
		}
	} else if !os.IsNotExist(err) {
		log.Fatal(err)
	} else if err := save(path, g); err != nil {
		log.Fatal(err)
	}
	fmt.Println("OBS     http://127.0.0.1:18767/web/\nПанель  http://127.0.0.1:18767/web/panel.html\nДанные ", path)
	log.Fatal(http.ListenAndServe("127.0.0.1:18767", handler(path, g)))
}
