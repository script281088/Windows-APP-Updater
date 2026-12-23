package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	appName    = "Windows APP Updater"
	appVersion = "1.1.1"
)

type Item struct {
	Key       string `json:"key"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Available string `json:"available"`
	Source    string `json:"source"`
	Explicit  bool   `json:"explicit"`
	Status    string `json:"status"` // "" | wait | download | verify | install | ok | fail
	Percent   int    `json:"percent"`
	Message   string `json:"message"`
	Link      string `json:"link"`
	NoLink    bool   `json:"noLink"`
	CanForce  bool   `json:"canForce"` // поможет повтор с --force
}

type Skipped struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Settings struct {
	IncludeUnknown bool      `json:"includeUnknown"`
	Skipped        []Skipped `json:"skipped"`
}

// State целиком уходит в окно при каждом изменении.
type State struct {
	Phase     string   `json:"phase"` // checking | ready | updating | done | error | nowinget | fixing
	Items     []Item   `json:"items"`
	Current   string   `json:"current"`
	Total     int      `json:"total"`
	Finished  int      `json:"finished"`
	OK        int      `json:"ok"`
	Failed    int      `json:"failed"`
	Stopping  bool     `json:"stopping"`
	Reboot    bool     `json:"reboot"`
	CheckedAt string   `json:"checkedAt"`
	Error     string   `json:"error"`
	Settings  Settings `json:"settings"`
	Admin     bool     `json:"admin"`
	Theme     string   `json:"theme"`   // system | light | dark
	Copied    string   `json:"copied"`  // ключ приложения, чью ссылку скопировали
	CopiedN   int      `json:"copiedN"` // растёт с каждым копированием
	App       string   `json:"app"`
}

type App struct {
	mu       sync.Mutex
	st       State
	send     func(string) // передаёт JSON в окно
	quit     func()
	exitIdle bool // окно закрыли во время установки: выйти, когда она закончится
	kill     context.CancelFunc
	killed   bool
	dir      string
	log      *os.File

	links     map[string]savedLink
	stopLinks context.CancelFunc
	retheme   func() // перекрашивает окно вслед за темой
}

func NewApp(dir string, admin bool) *App {
	a := &App{dir: dir, send: func(string) {}, quit: func() {}, retheme: func() {}}
	a.st = State{Phase: "checking", Admin: admin, App: appVersion, Items: []Item{}, Theme: readTheme()}
	a.readLinks()
	if b, err := os.ReadFile(a.settingsPath()); err == nil {
		_ = json.Unmarshal(b, &a.st.Settings)
	}
	if a.st.Settings.Skipped == nil {
		a.st.Settings.Skipped = []Skipped{}
	}
	mode := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(a.LogPath()); err == nil && fi.Size() > 2<<20 {
		mode = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	a.log, _ = os.OpenFile(a.LogPath(), mode, 0o644)
	return a
}

func (a *App) settingsPath() string { return filepath.Join(a.dir, "settings.json") }
func (a *App) LogPath() string      { return filepath.Join(a.dir, "updater.log") }

func (a *App) logf(format string, v ...any) {
	if a.log != nil {
		fmt.Fprintf(a.log, time.Now().Format("2006-01-02 15:04:05 ")+format+"\r\n", v...)
	}
}

// change меняет состояние под замком и отправляет его в окно.
func (a *App) change(f func(s *State)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f(&a.st)
	b, _ := json.Marshal(a.st)
	a.send(string(b))
}

func (a *App) Busy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.st.Phase == "updating" || a.st.Phase == "fixing"
}

// FinishInBackground: текущая установка доводится до конца, новые не начинаются.
func (a *App) FinishInBackground() {
	a.change(func(s *State) { s.Stopping = true; a.exitIdle = true })
}

func (a *App) leaveIfAsked() {
	a.mu.Lock()
	leave := a.exitIdle
	a.mu.Unlock()
	if leave {
		a.quit()
	}
}

type command struct {
	Cmd  string   `json:"cmd"`
	Keys []string `json:"keys"`
	ID   string   `json:"id"`
	Key  string   `json:"key"`
	Name string   `json:"name"`
	On   bool     `json:"on"`
}

func (a *App) Handle(msg string) {
	var c command
	if json.Unmarshal([]byte(msg), &c) != nil {
		return
	}
	switch c.Cmd {
	case "ready":
		a.change(func(*State) {})
	case "check":
		go a.Check()
	case "update":
		go a.Update(c.Keys, false)
	case "force": // только по кнопке «Заменить всё равно» и только для одного приложения
		if a.canForce(c.Key) {
			go a.Update([]string{c.Key}, true)
		}
	case "stop":
		a.change(func(s *State) { s.Stopping = s.Phase == "updating" })
	case "kill":
		a.mu.Lock()
		if a.st.Phase == "updating" && a.kill != nil {
			a.st.Stopping, a.killed = true, true
			a.kill()
		}
		a.mu.Unlock()
	case "skip":
		a.change(func(s *State) {
			if s.Phase == "updating" {
				return
			}
			kept := []Item{}
			name := ""
			for _, it := range s.Items {
				if it.ID == c.ID {
					name = it.Name
				} else {
					kept = append(kept, it)
				}
			}
			if name != "" {
				s.Items = kept
				s.Settings.Skipped = append(s.Settings.Skipped, Skipped{c.ID, name})
				a.save(s.Settings)
			}
		})
	case "unskip":
		a.change(func(s *State) {
			kept := []Skipped{}
			for _, x := range s.Settings.Skipped {
				if x.ID != c.ID {
					kept = append(kept, x)
				}
			}
			s.Settings.Skipped = kept
			a.save(s.Settings)
		})
		go a.Check()
	case "unknown":
		a.change(func(s *State) { s.Settings.IncludeUnknown = c.On; a.save(s.Settings) })
		go a.Check()
	case "theme":
		if c.Name != "system" && c.Name != "light" && c.Name != "dark" {
			return
		}
		if err := saveTheme(c.Name); err != nil {
			a.logf("тема не сохранена: %v", err)
		}
		a.change(func(s *State) { s.Theme = c.Name })
		a.retheme()
	case "open":
		if u := a.linkOf(c.Key); u != "" {
			openURL(u)
		}
	case "copy":
		if u := a.linkOf(c.Key); u != "" {
			if err := copyText(u); err != nil {
				a.logf("ссылка не скопирована: %v", err)
				return
			}
			a.change(func(s *State) { s.Copied = c.Key; s.CopiedN++ })
		}
	case "log":
		openFile(a.LogPath())
	case "admin":
		if !a.Busy() && restartAsAdmin() {
			a.quit()
		}
	case "fix":
		go a.Fix()
	}
}

func (a *App) save(s Settings) {
	b, _ := json.MarshalIndent(s, "", "  ")
	if err := os.WriteFile(a.settingsPath(), b, 0o644); err != nil {
		a.logf("настройки не сохранены: %v", err)
	}
}

// begin переводит в рабочую фазу; вторую операцию параллельно не запускает.
func (a *App) begin(phase string) bool {
	ok := false
	a.change(func(s *State) {
		busy := s.Phase == "updating" || s.Phase == "fixing" || (s.Phase == "checking" && a.kill != nil)
		if busy {
			return
		}
		ok = true
		s.Phase, s.Error, s.Stopping = phase, "", false
		a.killed = false
		a.kill = func() {}
	})
	return ok
}

func (a *App) end(f func(s *State)) {
	a.change(func(s *State) { a.kill = nil; f(s) })
}

func (a *App) Check() {
	if !a.begin("checking") {
		return
	}
	path := findWinget()
	if path == "" {
		a.logf("winget не найден")
		a.end(func(s *State) { s.Phase, s.Items = "nowinget", []Item{} })
		return
	}
	a.mu.Lock()
	set := a.st.Settings
	a.mu.Unlock()
	args := []string{"upgrade", "--accept-source-agreements", "--disable-interactivity"}
	if set.IncludeUnknown {
		args = append(args, "--include-unknown")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	out, code, err := a.run(ctx, path, args, nil)
	pkgs := ParseUpgrades(out)
	if len(pkgs) == 0 && (err != nil || (code != 0 && code != 0x8A15002B && code != 0x8A150014)) {
		msg := Explain(code).Message
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			msg = "winget не ответил за 4 минуты. Проверьте интернет и повторите."
		} else if err != nil {
			msg = "Не удалось запустить winget: " + err.Error()
		} else if _, known := failures[code]; !known {
			msg = fmt.Sprintf("winget не смог получить список обновлений. Проверьте интернет и повторите. Код 0x%X.", code)
		}
		a.end(func(s *State) { s.Phase, s.Items, s.Error = "error", []Item{}, msg })
		return
	}
	for _, p := range pkgs {
		if strings.HasSuffix(p.ID, ellipsis) {
			pkgs = a.restoreIDs(ctx, path, pkgs)
			break
		}
	}
	known := map[string]string{}
	a.mu.Lock()
	for id, l := range a.links {
		known[id] = l.URL
	}
	a.mu.Unlock()
	skip := map[string]bool{}
	for _, x := range set.Skipped {
		skip[x.ID] = true
	}
	items, seen := []Item{}, map[string]bool{}
	for _, p := range pkgs {
		key := p.ID + "|" + p.Version
		if skip[p.ID] || seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, Item{Key: key, ID: p.ID, Name: p.Name, Version: p.Version,
			Available: p.Available, Source: p.Source, Explicit: p.Explicit, Percent: -1})
		if l, ok := known[p.ID]; ok {
			items[len(items)-1].Link = l
		}
	}
	// Обновление самого winget закрывает его процесс, поэтому оно всегда последнее.
	sort.SliceStable(items, func(i, j int) bool { return !isSelf(items[i].ID) && isSelf(items[j].ID) })
	a.end(func(s *State) {
		s.Phase, s.Items, s.Reboot = "ready", items, false
		s.CheckedAt = time.Now().Format("15:04")
	})
	go a.loadLinks()
}

// restoreIDs: winget до 2024 года обрезает длинные идентификаторы многоточием.
// Полные берём из `winget export`.
func (a *App) restoreIDs(ctx context.Context, path string, pkgs []Package) []Package {
	f := filepath.Join(os.TempDir(), fmt.Sprintf("windows-app-updater-%d.json", os.Getpid()))
	defer os.Remove(f)
	a.run(ctx, path, []string{"export", "-o", f, "--accept-source-agreements", "--disable-interactivity"}, nil)
	var doc struct {
		Sources []struct {
			Packages []struct{ PackageIdentifier string }
		}
	}
	if b, err := os.ReadFile(f); err == nil {
		_ = json.Unmarshal(b, &doc)
	}
	res := pkgs[:0]
	for _, p := range pkgs {
		if prefix, cut := strings.CutSuffix(p.ID, ellipsis); cut {
			var hits []string
			for _, s := range doc.Sources {
				for _, q := range s.Packages {
					if strings.HasPrefix(q.PackageIdentifier, prefix) {
						hits = append(hits, q.PackageIdentifier)
					}
				}
			}
			if len(hits) != 1 {
				a.logf("не удалось восстановить идентификатор %s", p.ID)
				continue
			}
			p.ID = hits[0]
		}
		res = append(res, p)
	}
	return res
}

func (a *App) canForce(key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, it := range a.st.Items {
		if it.Key == key {
			return it.CanForce
		}
	}
	return false
}

func (a *App) Update(keys []string, force bool) {
	if len(keys) == 0 || !a.begin("updating") {
		return
	}
	a.mu.Lock()
	if a.stopLinks != nil {
		a.stopLinks()
	}
	a.mu.Unlock()
	path := findWinget()
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	var queue []Item
	a.change(func(s *State) {
		s.Finished, s.OK, s.Failed, s.Current = 0, 0, 0, "" // Reboot держим до новой проверки
		for i := range s.Items {
			it := &s.Items[i]
			if want[it.Key] && it.Status != "ok" {
				it.Status, it.Message, it.Percent, it.CanForce = "wait", "", -1, false
				queue = append(queue, *it)
			}
		}
		s.Total = len(queue)
	})
	for _, it := range queue {
		a.mu.Lock()
		stop := a.st.Stopping
		a.mu.Unlock()
		if stop {
			break
		}
		a.updateOne(path, it, force)
	}
	a.end(func(s *State) {
		for i := range s.Items {
			if s.Items[i].Status == "wait" {
				s.Items[i].Status = ""
			}
		}
		s.Phase, s.Current, s.Stopping = "done", "", false
	})
	go a.loadLinks()
	a.leaveIfAsked()
}

func isSelf(id string) bool { return id == "Microsoft.AppInstaller" || id == "9NBLGGH4NNS1" }

func (a *App) updateOne(path string, it Item, force bool) {
	set := func(f func(x *Item)) {
		a.change(func(s *State) {
			for i := range s.Items {
				if s.Items[i].Key == it.Key {
					f(&s.Items[i])
				}
			}
		})
	}
	a.change(func(s *State) { s.Current = it.Key })
	set(func(x *Item) { x.Status = "download" })

	args := []string{"upgrade", "--id", it.ID, "--exact", "--silent", "--include-unknown",
		"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}
	if it.Source != "" {
		args = append(args, "--source", it.Source)
	}
	if force {
		args = append(args, "--force")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.mu.Lock()
	a.kill, a.killed = cancel, false
	a.mu.Unlock()

	tr := NewTracker()
	_, code, err := a.run(ctx, path, args, func(chunk string) {
		if !tr.Feed(chunk) {
			return
		}
		set(func(x *Item) {
			x.Percent = tr.Percent
			x.Status = [...]string{"download", "download", "verify", "install"}[tr.Phase]
		})
	})
	res := Explain(code)
	a.mu.Lock()
	killed := a.killed
	a.kill = func() {}
	a.mu.Unlock()
	if killed {
		res = Outcome{Message: "Прервано. Если установщик уже запустился, он может работать дальше."}
	} else if err != nil {
		res = Outcome{Message: "Не удалось запустить winget: " + err.Error()}
	}
	a.change(func(s *State) {
		s.Finished++
		if res.OK {
			s.OK++
		} else {
			s.Failed++
		}
		s.Reboot = s.Reboot || res.Reboot
		for i := range s.Items {
			if x := &s.Items[i]; x.Key == it.Key {
				x.Percent, x.Message, x.Status = -1, res.Message, "fail"
				x.CanForce = code == codeModified && !force && !killed
				if res.OK {
					x.Status = "ok"
				}
			}
		}
	})
}

// run запускает winget без окна консоли и отдаёт вывод по мере появления.
func (a *App) run(ctx context.Context, path string, args []string, feed func(string)) (string, uint32, error) {
	a.logf("> winget %s", strings.Join(args, " "))
	cmd := &exec.Cmd{Path: path, Args: append([]string{path}, args...), Dir: os.TempDir()}
	hideWindow(cmd)
	r, w, err := os.Pipe()
	if err != nil {
		return "", 0, err
	}
	defer r.Close()
	cmd.Stdout, cmd.Stderr = w, w
	if err = cmd.Start(); err != nil {
		w.Close()
		a.logf("ошибка запуска: %v", err)
		return "", 0, err
	}
	w.Close()
	var out strings.Builder
	read := make(chan struct{})
	go func() {
		defer close(read)
		br := bufio.NewReader(r)
		var part strings.Builder
		flush := func() {
			s := part.String()
			part.Reset()
			if t := strings.TrimSpace(s); len(t) > 1 && !strings.ContainsAny(t, "█▒") {
				a.logf("  %s", t)
			}
			if feed != nil {
				feed(s)
			}
		}
		for {
			c, _, e := br.ReadRune()
			if e != nil {
				flush()
				if e != io.EOF {
					a.logf("чтение вывода: %v", e)
				}
				return
			}
			out.WriteRune(c)
			if c == '\r' || c == '\n' {
				flush()
			} else {
				part.WriteRune(c)
			}
		}
	}()
	exited := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = cmd.Process.Kill()
		case <-exited:
		}
	}()
	werr := cmd.Wait()
	close(exited)
	// Установщик мог унаследовать канал и остаться в фоне: не ждём его вечно.
	select {
	case <-read:
	case <-time.After(2 * time.Second):
		r.Close()
		<-read
	}
	var ee *exec.ExitError
	if werr != nil && !errors.As(werr, &ee) {
		return out.String(), 0, werr
	}
	code := uint32(cmd.ProcessState.ExitCode())
	a.logf("код выхода 0x%X", code)
	return out.String(), code, nil
}

// Fix ставит winget, если его нет в системе.
func (a *App) Fix() {
	if !a.begin("fixing") {
		return
	}
	err := installWinget(func(s string) {
		a.logf("%s", s)
		a.change(func(st *State) { st.Current = s })
	})
	a.end(func(s *State) {
		s.Current = ""
		if err != nil {
			a.logf("установка winget: %v", err)
			s.Phase, s.Error = "nowinget", err.Error()
		} else {
			s.Phase = "checking"
		}
	})
	a.leaveIfAsked()
	if err == nil {
		a.Check()
	}
}
