// Windows APP Updater — окно для `winget upgrade`.
package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

//go:embed ui/index.html
var page string

func main() {
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Windows APP Updater")
	_ = os.MkdirAll(dir, 0o755)
	mode := ""
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	switch mode {
	case "--components": // вызывает установщик
		os.Exit(installComponents())
	case "--serve": // отладка: интерфейс в браузере
		serve(NewApp(dir, isAdmin()), func(u string) error { fmt.Println(u); return nil })
		return
	case "--elevated": // ждём, пока закроется окно без прав администратора
		for i := 0; i < 20 && alreadyRunning(); i++ {
			time.Sleep(200 * time.Millisecond)
		}
	}
	if alreadyRunning() {
		return
	}
	app := NewApp(dir, isAdmin())
	if !hasWebView() {
		const yesNo, question, errorIcon = 0x4, 0x20, 0x10
		if messageBox(0, "Для окна программы нужен компонент Microsoft WebView2.\n\nСкачать и установить его сейчас?", yesNo|question) != 6 {
			return
		}
		if err := installWebView(func(s string) { app.logf("%s", s) }); err != nil {
			app.logf("%v", err)
			messageBox(0, err.Error(), errorIcon)
			return
		}
	}
	runWindow(app)
}

func installComponents() int {
	say := func(s string) { _, _ = os.Stdout.Write(append(toANSI(s), '\r', '\n')) }
	code := 0
	if hasWebView() {
		say("WebView2 уже установлен")
	} else if err := installWebView(say); err != nil {
		say(err.Error())
		code |= 1
	} else {
		say("WebView2 установлен")
	}
	if findWinget() != "" {
		say("winget уже установлен")
	} else if err := installWinget(say); err != nil {
		say(err.Error())
		code |= 2
	} else {
		say("winget установлен")
	}
	return code
}
