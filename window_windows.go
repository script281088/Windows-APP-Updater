package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClass = user32.NewProc("RegisterClassExW")
	pCreateWindow  = user32.NewProc("CreateWindowExW")
	pDefWindowProc = user32.NewProc("DefWindowProcW")
	pGetMessage    = user32.NewProc("GetMessageW")
	pTranslate     = user32.NewProc("TranslateMessage")
	pDispatch      = user32.NewProc("DispatchMessageW")
	pPostMessage   = user32.NewProc("PostMessageW")
	pPostQuit      = user32.NewProc("PostQuitMessage")
	pShowWindow    = user32.NewProc("ShowWindow")
	pDestroyWindow = user32.NewProc("DestroyWindow")
	pLoadIcon      = user32.NewProc("LoadIconW")
	pLoadCursor    = user32.NewProc("LoadCursorW")
	pFindWindow    = user32.NewProc("FindWindowW")
	pSetForeground = user32.NewProc("SetForegroundWindow")
	pGetDpiSystem  = user32.NewProc("GetDpiForSystem")
	pGetDpiWindow  = user32.NewProc("GetDpiForWindow")
	pSetWindowPos  = user32.NewProc("SetWindowPos")
	pMessageBox    = user32.NewProc("MessageBoxW")
	pSystemMetrics = user32.NewProc("GetSystemMetrics")
	pSetClassLong  = user32.NewProc("SetClassLongPtrW")
	pInvalidate    = user32.NewProc("InvalidateRect")
	pSolidBrush    = gdi32.NewProc("CreateSolidBrush")
	pDwmSet        = dwmapi.NewProc("DwmSetWindowAttribute")
	pGetModule     = kernel32.NewProc("GetModuleHandleW")
)

const (
	windowClass = "WindowsAppUpdaterWindow"

	wmDestroy       = 0x0002
	wmMove          = 0x0003
	wmSize          = 0x0005
	wmSetFocus      = 0x0007
	wmClose         = 0x0010
	wmSettingChange = 0x001A
	wmGetMinMax     = 0x0024
	wmDpiChanged    = 0x02E0
	wmFlush         = 0x8001 // WM_APP+1: есть сообщения для страницы
	wmQuit          = 0x8002
	wmTheme         = 0x8003
)

type wndClass struct {
	size, style            uint32
	proc                   uintptr
	clsExtra, wndExtra     int32
	inst, icon, cursor, bg uintptr
	menu, name             *uint16
	iconSm                 uintptr
}

type point struct{ x, y int32 }

type message struct {
	hwnd    uintptr
	id      uint32
	wp, lp  uintptr
	time    uint32
	pt      point
	private uint32
}

func u16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

func messageBox(hwnd uintptr, text string, flags uintptr) int {
	r, _, _ := pMessageBox.Call(hwnd, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(appName))), flags)
	return int(r)
}

func isAdmin() bool { return windows.GetCurrentProcessToken().IsElevated() }

func restartAsAdmin() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return windows.ShellExecute(0, u16("runas"), u16(exe), u16("--elevated"), nil, windows.SW_SHOWNORMAL) == nil
}

func openFile(p string) {
	_ = windows.ShellExecute(0, u16("open"), u16("notepad.exe"), u16(`"`+p+`"`), nil, windows.SW_SHOWNORMAL)
}

func openEdge(url string) error {
	return windows.ShellExecute(0, u16("open"), u16("msedge.exe"), u16("--app="+url+" --window-size=760,680"), nil, windows.SW_SHOWNORMAL)
}

// Тему хранит реестр: её же читает и записывает установщик.
const settingsKey = `Software\Windows APP Updater`

func readTheme() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, settingsKey, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		if v, _, err := k.GetStringValue("Theme"); err == nil && (v == "light" || v == "dark") {
			return v
		}
	}
	return "system"
}

func saveTheme(name string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, settingsKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue("Theme", name)
}

func openURL(u string) {
	_ = windows.ShellExecute(0, u16("open"), u16(u), nil, nil, windows.SW_SHOWNORMAL)
}

// copyText кладёт текст в буфер обмена. Страница сама этого не может:
// WebView2 разрешает доступ к буферу только сайтам с https.
func copyText(s string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	text, err := windows.UTF16FromString(s)
	if err != nil {
		return err
	}
	opened := false
	for range 10 { // буфер может ненадолго занять другая программа
		if r, _, _ := user32.NewProc("OpenClipboard").Call(0); r != 0 {
			opened = true
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !opened {
		return errors.New("буфер обмена занят")
	}
	defer user32.NewProc("CloseClipboard").Call()
	user32.NewProc("EmptyClipboard").Call()
	const moveable, unicodeText = 0x2, 13
	size := uintptr(len(text) * 2)
	h, _, err := kernel32.NewProc("GlobalAlloc").Call(moveable, size)
	if h == 0 {
		return err
	}
	p, _, err := kernel32.NewProc("GlobalLock").Call(h)
	if p == 0 {
		return err
	}
	kernel32.NewProc("RtlMoveMemory").Call(p, uintptr(unsafe.Pointer(&text[0])), size)
	kernel32.NewProc("GlobalUnlock").Call(h)
	if r, _, err := user32.NewProc("SetClipboardData").Call(unicodeText, h); r == 0 {
		kernel32.NewProc("GlobalFree").Call(h)
		return err
	}
	return nil
}

func darkTheme() bool {
	switch readTheme() {
	case "dark":
		return true
	case "light":
		return false
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

// Window — обычное окно Windows, внутри которого рисует WebView2.
type Window struct {
	hwnd  uintptr
	web   *edge.Chromium
	app   *App
	ready bool
	mu    sync.Mutex
	queue []string
}

// Send можно вызывать из любого потока. Страница получает состояние целиком,
// поэтому в очереди хватает последнего.
func (w *Window) Send(js string) {
	w.mu.Lock()
	w.queue = append(w.queue[:0], js)
	w.mu.Unlock()
	pPostMessage.Call(w.hwnd, wmFlush, 0, 0)
}

func (w *Window) flush() {
	if !w.ready {
		return
	}
	w.mu.Lock()
	q := w.queue
	w.queue = nil
	w.mu.Unlock()
	for _, s := range q {
		w.web.Eval("window.show&&show(" + s + ")")
	}
}

func (w *Window) theme() {
	dark := uintptr(0)
	color := uintptr(0xF5F7F4) // BGR фона страницы
	if darkTheme() {
		dark, color = 1, 0x202020
	}
	v, c := uint32(dark), uint32(color)
	pDwmSet.Call(w.hwnd, 20, uintptr(unsafe.Pointer(&v)), 4)
	pDwmSet.Call(w.hwnd, 35, uintptr(unsafe.Pointer(&c)), 4) // цвет заголовка, Windows 11
	brush, _, _ := pSolidBrush.Call(color)
	bgIndex := -10
	pSetClassLong.Call(w.hwnd, uintptr(bgIndex), brush)
	pInvalidate.Call(w.hwnd, 0, 1)
	if w.ready {
		w.web.SetBackgroundColour(uint8(c), uint8(c>>8), uint8(c>>16), 255)
	}
}

func (w *Window) proc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmFlush:
		w.flush()
		return 0
	case wmQuit:
		pDestroyWindow.Call(hwnd)
		return 0
	case wmSize:
		if w.ready {
			w.web.Resize()
		}
		return 0
	case wmMove:
		if w.ready {
			_ = w.web.NotifyParentWindowPositionChanged()
		}
	case wmSetFocus:
		if w.ready {
			w.web.Focus()
		}
	case wmSettingChange, wmTheme:
		w.theme()
	case wmDpiChanged:
		r := (*[4]int32)(*(*unsafe.Pointer)(unsafe.Pointer(&lp)))
		pSetWindowPos.Call(hwnd, 0, uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), 0x14)
		return 0
	case wmGetMinMax:
		dpi, _, _ := pGetDpiWindow.Call(hwnd)
		if dpi == 0 {
			dpi = 96
		}
		m := (*[5]point)(*(*unsafe.Pointer)(unsafe.Pointer(&lp)))
		m[3] = point{int32(480 * dpi / 96), int32(420 * dpi / 96)}
		return 0
	case wmClose:
		if w.app.Busy() {
			const yesNo, question = 0x4, 0x20
			if messageBox(hwnd, "Сейчас устанавливается приложение.\n\nЗакрыть окно? Текущая установка закончится в фоне, остальные не начнутся.", yesNo|question) != 6 {
				return 0
			}
			pShowWindow.Call(hwnd, 0)
			w.app.FinishInBackground()
			if !w.app.Busy() { // закончилось, пока был открыт вопрос
				pDestroyWindow.Call(hwnd)
			}
			return 0
		}
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		if w.web != nil {
			w.web.ShuttingDown()
		}
		pPostQuit.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

func runWindow(app *App) {
	runtime.LockOSThread()
	w := &Window{app: app}
	inst, _, _ := pGetModule.Call(0)
	icon, _, _ := pLoadIcon.Call(inst, 1)
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	cls := wndClass{proc: windows.NewCallback(w.proc), inst: inst, icon: icon, iconSm: icon, cursor: cursor, name: u16(windowClass)}
	cls.size = uint32(unsafe.Sizeof(cls))
	pRegisterClass.Call(uintptr(unsafe.Pointer(&cls)))

	dpi := uintptr(96)
	if pGetDpiSystem.Find() == nil {
		dpi, _, _ = pGetDpiSystem.Call()
	}
	sw, _, _ := pSystemMetrics.Call(0)
	sh, _, _ := pSystemMetrics.Call(1)
	cw, ch := min(760*dpi/96, sw), min(680*dpi/96, sh*9/10)
	title := appName
	if isAdmin() {
		title += " (администратор)"
	}
	const overlapped = 0x00CF0000
	w.hwnd, _, _ = pCreateWindow.Call(0, uintptr(unsafe.Pointer(u16(windowClass))), uintptr(unsafe.Pointer(u16(title))),
		overlapped, (sw-cw)/2, (sh-ch)/2, cw, ch, 0, 0, inst, 0)
	if w.hwnd == 0 {
		messageBox(0, "Не удалось создать окно программы.", 0x10)
		return
	}
	w.theme()
	pShowWindow.Call(w.hwnd, 1)

	app.send = w.Send
	app.retheme = func() { pPostMessage.Call(w.hwnd, wmTheme, 0, 0) }
	app.quit = func() { pPostMessage.Call(w.hwnd, wmQuit, 0, 0) }

	web := edge.NewChromium()
	web.DataPath = filepath.Join(app.dir, "WebView2")
	if isAdmin() {
		web.DataPath += "-admin"
	}
	web.SetErrorCallback(func(err error) {
		// Встроенный движок не запустился: показываем тот же интерфейс в окне Edge.
		app.logf("WebView2: %v", err)
		pShowWindow.Call(w.hwnd, 0)
		serve(app, openEdge)
		os.Exit(0)
	})
	web.MessageCallback = func(msg string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		app.Handle(msg)
	}
	web.Embed(w.hwnd)
	w.web, w.ready = web, true
	if c3 := web.GetController().GetICoreWebView2Controller3(); c3 != nil {
		_ = c3.PutShouldDetectMonitorScaleChanges(true)
	}
	if s, err := web.GetSettings(); err == nil {
		_ = s.PutAreDevToolsEnabled(false)
		_ = s.PutAreDefaultContextMenusEnabled(false)
		_ = s.PutIsStatusBarEnabled(false)
		_ = s.PutIsZoomControlEnabled(false)
		_ = s.PutAreBrowserAcceleratorKeysEnabled(false)
	}
	w.theme()
	web.Resize()
	web.NavigateToString(themedPage(app))
	web.Focus()
	go app.Check()

	var m message
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// alreadyRunning показывает открытое окно, если программа уже запущена.
func alreadyRunning() bool {
	h, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(u16(windowClass))), 0)
	if h == 0 {
		return false
	}
	pShowWindow.Call(h, 9)
	pSetForeground.Call(h)
	return true
}

func toANSI(s string) []byte { // nsExec в установщике читает вывод в кодировке системы
	w, err := windows.UTF16FromString(s)
	if err != nil {
		return nil
	}
	p := kernel32.NewProc("WideCharToMultiByte")
	buf := make([]byte, len(w)*4)
	n, _, _ := p.Call(0, 0, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
	return buf[:n]
}
