package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// themedPage сразу задаёт выбранную тему, чтобы окно не мигало при открытии.
func themedPage(app *App) string {
	app.mu.Lock()
	defer app.mu.Unlock()
	return strings.Replace(page, `data-theme="system"`, `data-theme="`+app.st.Theme+`"`, 1)
}

// serve — запасной вариант без WebView2: та же страница через локальный адрес.
// Доступ только с этого компьютера и только по одноразовому ключу.
func serve(app *App, open func(url string) error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		app.logf("локальный сервер: %v", err)
		return
	}
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	key := hex.EncodeToString(raw)
	host := ln.Addr().String()

	var mu sync.Mutex
	clients := map[chan string]bool{}
	last := ""
	done := make(chan struct{})
	var once sync.Once
	app.quit = func() { once.Do(func() { close(done) }) }
	app.send = func(s string) {
		mu.Lock()
		defer mu.Unlock()
		last = s
		for c := range clients {
			select {
			case <-c:
			default:
			}
			c <- s
		}
	}
	guard := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Host != host || r.URL.Query().Get("key") != key {
				http.Error(w, "нет доступа", http.StatusForbidden)
				return
			}
			h(w, r)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", guard(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, themedPage(app))
	}))
	mux.HandleFunc("/send", guard(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		app.Handle(string(b))
	}))
	mux.HandleFunc("/events", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		c := make(chan string, 1)
		mu.Lock()
		clients[c] = true
		if last != "" {
			c <- last
		}
		mu.Unlock()
		for {
			select {
			case s := <-c:
				fmt.Fprintf(w, "data: %s\n\n", s)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				mu.Lock()
				delete(clients, c)
				mu.Unlock()
				time.AfterFunc(4*time.Second, func() { // страницу закрыли, а не обновили
					mu.Lock()
					n := len(clients)
					mu.Unlock()
					if n > 0 {
						return
					}
					if app.Busy() {
						app.FinishInBackground()
					} else {
						app.quit()
					}
				})
				return
			}
		}
	}))
	go func() { _ = http.Serve(ln, mux) }()
	if err := open("http://" + host + "/?key=" + key); err != nil {
		app.logf("Edge: %v", err)
		return
	}
	go app.Check()
	<-done
}
