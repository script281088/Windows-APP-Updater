package main

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Подписи полей в `winget show` на всех языках winget.
var (
	homeLabels      = map[string]bool{"Home page": true, "Homepage": true, "Page d’accueil": true, "Página inicial": true, "Página principal": true, "Startseite": true, "Домашняя страница": true, "ホーム ページ": true, "主页": true, "首頁": true, "홈페이지": true}
	publisherLabels = map[string]bool{"Dirección URL del editor": true, "Herausgeber-URL": true, "ID de l’Editeur": true, "Publisher Url": true, "URL do Fornecedor": true, "URL editore": true, "URL-адрес издателя": true, "发布服务器 URL": true, "発行元 URL": true, "發行者 URL": true, "게시자 URL": true}
)

const (
	linkTTL     = 30 * 24 * time.Hour
	linkWorkers = 2
)

// ParseSite достаёт из `winget show` сайт приложения, а если его нет — издателя.
func ParseSite(out string) string {
	home, publisher := "", ""
	for _, raw := range strings.Split(out, "\n") {
		l := lastFrame(raw)
		i := strings.Index(l, "http")
		if i <= 0 || l[0] == ' ' { // с отступом идут описание и данные установщика
			continue
		}
		label := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(l[:i]), ":："))
		u := safeURL(l[i:])
		if u == "" {
			continue
		}
		if homeLabels[label] && home == "" {
			home = u
		}
		if publisherLabels[label] && publisher == "" {
			publisher = u
		}
	}
	if home != "" {
		return home
	}
	return publisher
}

// safeURL пропускает только обычные веб-адреса: ссылка потом открывается в системе.
func safeURL(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 2000 || strings.ContainsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '"' }) {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return ""
	}
	return s
}

// CatalogLink — запасная ссылка: страница пакета в каталоге winget или Microsoft Store.
func CatalogLink(id, source string) string {
	switch source {
	case "msstore":
		return "https://apps.microsoft.com/detail/" + url.PathEscape(id)
	case "winget", "":
		first, _ := utf8.DecodeRuneInString(id)
		parts := strings.Split(id, ".")
		for i := range parts {
			parts[i] = url.PathEscape(parts[i])
		}
		return "https://github.com/microsoft/winget-pkgs/tree/master/manifests/" +
			url.PathEscape(strings.ToLower(string(first))) + "/" + strings.Join(parts, "/")
	}
	return ""
}

type savedLink struct {
	URL string    `json:"url"`
	At  time.Time `json:"at"`
}

func (a *App) linksPath() string { return filepath.Join(a.dir, "links.json") }

func (a *App) readLinks() {
	a.links = map[string]savedLink{}
	if b, err := os.ReadFile(a.linksPath()); err == nil {
		_ = json.Unmarshal(b, &a.links)
	}
	if a.links == nil {
		a.links = map[string]savedLink{}
	}
	for id, l := range a.links {
		if time.Since(l.At) > linkTTL || safeURL(l.URL) == "" {
			delete(a.links, id)
		}
	}
}

// loadLinks в фоне узнаёт сайты приложений, у которых ссылки ещё нет.
// Перед установкой обновлений поиск прерывается, чтобы не мешать winget.
func (a *App) loadLinks() {
	path := findWinget()
	ctx, cancel := context.WithCancel(context.Background())
	var queue []Item
	a.mu.Lock()
	if a.stopLinks != nil {
		a.stopLinks()
	}
	a.stopLinks = cancel
	for _, it := range a.st.Items {
		if it.Link == "" {
			queue = append(queue, it)
		}
	}
	a.mu.Unlock()
	if path == "" {
		return
	}
	jobs := make(chan Item)
	for range linkWorkers {
		go func() {
			for it := range jobs {
				a.findLink(ctx, path, it)
			}
		}()
	}
	defer close(jobs)
	for _, it := range queue {
		select {
		case jobs <- it:
		case <-ctx.Done():
			return
		}
	}
}

func (a *App) findLink(parent context.Context, path string, it Item) {
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	args := []string{"show", "--id", it.ID, "--exact", "--accept-source-agreements", "--disable-interactivity"}
	if it.Source != "" {
		args = append(args, "--source", it.Source)
	}
	out, code, err := a.run(ctx, path, args, nil)
	if parent.Err() != nil {
		return
	}
	link := ""
	if err == nil && code == 0 {
		link = ParseSite(out)
	}
	found := link != ""
	if !found {
		link = CatalogLink(it.ID, it.Source)
	}
	a.change(func(s *State) {
		for i := range s.Items {
			if s.Items[i].ID == it.ID {
				s.Items[i].Link, s.Items[i].NoLink = link, link == ""
			}
		}
		if found {
			a.links[it.ID] = savedLink{link, time.Now()}
			b, _ := json.Marshal(a.links)
			_ = os.WriteFile(a.linksPath(), b, 0o644)
		}
	})
}

func (a *App) linkOf(key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, it := range a.st.Items {
		if it.Key == key {
			return safeURL(it.Link)
		}
	}
	return ""
}
