package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	wingetFamily  = "Microsoft.DesktopAppInstaller_8wekyb3d8bbwe"
	wingetRelease = "https://github.com/microsoft/winget-cli/releases/latest/download/"
	webviewURL    = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
)

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func exists(p string) bool {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return false
	}
	// winget.exe в WindowsApps — псевдоним, а не обычный файл, поэтому не os.Stat.
	_, err = windows.GetFileAttributes(u)
	return err == nil
}

func findWinget() string {
	dirs := []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WindowsApps")}
	dirs = append(dirs, filepath.SplitList(os.Getenv("PATH"))...)
	for _, d := range dirs {
		if p := filepath.Join(d, "winget.exe"); filepath.IsAbs(p) && exists(p) {
			return p
		}
	}
	return ""
}

func hasWebView() bool {
	v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	return err == nil && v != ""
}

// systemProxy берёт прокси из параметров Windows: Go сам их не читает.
func systemProxy(r *http.Request) (*url.URL, error) {
	if u, err := http.ProxyFromEnvironment(r); u != nil || err != nil {
		return u, err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return nil, nil
	}
	defer k.Close()
	if on, _, _ := k.GetIntegerValue("ProxyEnable"); on == 0 {
		return nil, nil
	}
	server, _, _ := k.GetStringValue("ProxyServer")
	for _, part := range strings.Split(server, ";") {
		scheme, addr, multi := strings.Cut(part, "=")
		if !multi {
			addr = part
		} else if scheme != "https" {
			continue
		}
		if addr != "" {
			return url.Parse("http://" + strings.TrimPrefix(addr, "http://"))
		}
	}
	return nil, nil
}

func download(src, dst, title string, say func(string)) error {
	client := &http.Client{Transport: &http.Transport{Proxy: systemProxy,
		TLSHandshakeTimeout: 20 * time.Second, ResponseHeaderTimeout: 60 * time.Second}}
	resp, err := client.Get(src)
	if err != nil {
		say(err.Error())
		return fmt.Errorf("Не удалось скачать %s. Проверьте интернет и повторите.", title)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Не удалось скачать %s. Сервер ответил %s.", title, resp.Status)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	var got int64
	shown := -1
	buf := make([]byte, 256<<10)
	for {
		n, e := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				return err
			}
			got += int64(n)
			if resp.ContentLength > 0 {
				if p := int(got * 100 / resp.ContentLength); p/10 != shown {
					shown = p / 10
					say(fmt.Sprintf("Скачиваем %s: %d%%", title, p))
				}
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			say(e.Error())
			return fmt.Errorf("Скачивание %s прервалось. Проверьте интернет и повторите.", title)
		}
	}
	if resp.ContentLength > 0 && got != resp.ContentLength {
		return fmt.Errorf("Файл скачан не полностью: %s. Повторите попытку.", title)
	}
	return f.Close()
}

// checkSignature пропускает только файлы с действительной цифровой подписью.
func checkSignature(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	fi := windows.WinTrustFileInfo{Size: uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})), FilePath: p}
	d := windows.WinTrustData{
		Size:                            uint32(unsafe.Sizeof(windows.WinTrustData{})),
		UIChoice:                        windows.WTD_UI_NONE,
		UnionChoice:                     windows.WTD_CHOICE_FILE,
		StateAction:                     windows.WTD_STATEACTION_VERIFY,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&fi),
	}
	err = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &d)
	d.StateAction = windows.WTD_STATEACTION_CLOSE
	_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &d)
	if err != nil {
		return errors.New("Подпись скачанного файла недействительна, установка остановлена.")
	}
	return nil
}

func installWebView(say func(string)) error {
	if hasWebView() {
		return nil
	}
	dir, err := os.MkdirTemp("", "windows-app-updater")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	exe := filepath.Join(dir, "MicrosoftEdgeWebview2Setup.exe")
	if err := download(webviewURL, exe, "WebView2", say); err != nil {
		return err
	}
	if err := checkSignature(exe); err != nil {
		return err
	}
	say("Устанавливаем WebView2")
	cmd := exec.Command(exe, "/silent", "/install")
	hideWindow(cmd)
	err = cmd.Run()
	if hasWebView() {
		return nil
	}
	if err != nil {
		say(err.Error())
	}
	return errors.New("WebView2 не установился. Скачайте его с сайта Microsoft: developer.microsoft.com/microsoft-edge/webview2")
}

func powershell(script string, env ...string) (string, error) {
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command",
		"$ErrorActionPreference='Stop'; $ProgressPreference='SilentlyContinue'; [Console]::OutputEncoding=[Text.Encoding]::UTF8; "+script)
	cmd.Env = append(os.Environ(), env...)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func waitWinget(d time.Duration) bool {
	for end := time.Now().Add(d); ; time.Sleep(500 * time.Millisecond) {
		if findWinget() != "" {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}

func installWinget(say func(string)) error {
	if findWinget() != "" {
		return nil
	}
	// Чаще всего пакет уже есть в Windows 11, но не подключён к учётной записи.
	say("Подключаем winget")
	if _, err := powershell("Add-AppxPackage -RegisterByFamilyName -MainPackage " + wingetFamily); err == nil && waitWinget(8*time.Second) {
		return nil
	}
	dir, err := os.MkdirTemp("", "windows-app-updater")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	zipPath, bundle := filepath.Join(dir, "deps.zip"), filepath.Join(dir, "winget.msixbundle")
	if err := download(wingetRelease+"DesktopAppInstaller_Dependencies.zip", zipPath, "компоненты winget", say); err != nil {
		return err
	}
	if err := unpackDeps(zipPath, dir); err != nil {
		return err
	}
	if err := download(wingetRelease+wingetFamily+".msixbundle", bundle, "winget", say); err != nil {
		return err
	}
	say("Устанавливаем winget")
	// Подпись пакетов .appx и .msixbundle Windows проверяет сама.
	out, err := powershell(`
Get-ChildItem -LiteralPath $env:UPDATER_DIR -Filter *.appx | ForEach-Object {
  try { Add-AppxPackage -Path $_.FullName } catch { Write-Output $_.Exception.Message }
}
Add-AppxPackage -Path $env:UPDATER_BUNDLE -ForceApplicationShutdown`, "UPDATER_DIR="+dir, "UPDATER_BUNDLE="+bundle)
	if out != "" {
		for _, l := range strings.Split(out, "\n") {
			say(strings.TrimSpace(l))
		}
	}
	if waitWinget(20 * time.Second) {
		return nil
	}
	if err != nil {
		say(err.Error())
	}
	return errors.New("winget не установился. Установите «Установщик приложения» из Microsoft Store.")
}

func nativeArch() string {
	var process, machine uint16
	if windows.IsWow64Process2(windows.CurrentProcess(), &process, &machine) == nil && machine == 0xAA64 {
		return "arm64"
	}
	return "x64"
}

func unpackDeps(zipPath, dir string) error {
	z, err := zip.OpenReader(zipPath)
	if err != nil {
		return errors.New("Архив с компонентами winget повреждён. Повторите попытку.")
	}
	defer z.Close()
	n := 0
	for _, f := range z.File {
		arch, name, _ := strings.Cut(strings.ReplaceAll(f.Name, `\`, "/"), "/")
		if arch != nativeArch() || !strings.HasSuffix(name, ".appx") || strings.Contains(name, "/") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.Create(filepath.Join(dir, filepath.Base(name)))
		if err != nil {
			r.Close()
			return err
		}
		_, err = io.Copy(w, r)
		r.Close()
		w.Close()
		if err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return errors.New("В архиве winget нет компонентов для этого компьютера.")
	}
	return nil
}
