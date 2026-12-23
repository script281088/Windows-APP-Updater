package main

import (
	"strings"
	"testing"
)

func table(rows [][]string) string { // повторяет вёрстку TableOutput.cpp из winget
	w := make([]int, len(rows[0]))
	for _, r := range rows {
		for i, c := range r {
			w[i] = max(w[i], len(cells(c)))
		}
	}
	var b strings.Builder
	total := 0
	for i := range w {
		total += w[i]
		if i < len(w)-1 {
			total++
		}
	}
	for n, r := range rows {
		for i, c := range r {
			b.WriteString(c)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", w[i]-len(cells(c))+1))
			}
		}
		b.WriteString("\r\n")
		if n == 0 {
			b.WriteString(strings.Repeat("-", total) + "\r\n")
		}
	}
	return b.String()
}

var data = [][]string{
	{"Mozilla Firefox (x64 ru)", "Mozilla.Firefox", "145.0", "146.0.1", "winget"},
	{"微信 WeChat", "Tencent.WeChat", "< 3.9.1", "4.0.2", "winget"},
	{"7-Zip 24.09 (x64)", "7zip.7zip", "24.09", "25.01", "winget"},
	{"Очень длинное имя приложения — редактор", "XP8K0HKJFRXGCK", "Unknown", "1.0", "msstore"},
}

func TestLocales(t *testing.T) {
	for _, h := range [][]string{
		{"Имя", "ИД", "Версия", "Доступно", "Источник"},
		{"Name", "Id", "Version", "Available", "Source"},
		{"이름", "장치 ID", "버전", "사용 가능", "원본"},
		{"名称", "ID", "版本", "可用", "源"},
	} {
		out := "\r   - \r   \\ \r" + strings.Repeat(" ", 30) + "\r" + table(append([][]string{h}, data...)) +
			"Доступно обновлений: 4.\r\n\r\nДля следующих пакетов доступно обновление, но требуется явный выбор.\r\n" +
			table([][]string{h, {"Discord", "Discord.Discord", "1.0.9", "1.0.10", "winget"}}) + "1 обновление\r\n"
		got := ParseUpgrades(out)
		if len(got) != 5 {
			t.Fatalf("%v: %d строк: %+v", h, len(got), got)
		}
		for i, r := range data {
			g := got[i]
			if g.Name != r[0] || g.ID != r[1] || g.Version != r[2] || g.Available != r[3] || g.Source != r[4] || g.Explicit {
				t.Errorf("%v: %+v != %v", h, g, r)
			}
		}
		if !got[4].Explicit || got[4].ID != "Discord.Discord" {
			t.Errorf("явный выбор: %+v", got[4])
		}
	}
}

func TestSingleRowTightHeader(t *testing.T) {
	out := table([][]string{{"이름", "장치 ID", "버전", "사용 가능", "원본"}, {"Git", "Git.Git", "2.1", "2.2", "winget"}}) + "1 업그레이드\n"
	got := ParseUpgrades(out)
	if len(got) != 1 || got[0].ID != "Git.Git" || got[0].Available != "2.2" || got[0].Source != "winget" {
		t.Fatalf("%+v", got)
	}
}

func TestNoUpdates(t *testing.T) {
	if g := ParseUpgrades("Нет установленных пакетов, соответствующих критериям.\r\n"); len(g) != 0 {
		t.Fatal(g)
	}
}

func TestTracker(t *testing.T) {
	tr := NewTracker()
	step := func(s string, p Phase, pct int) {
		t.Helper()
		tr.Feed(s)
		if tr.Phase != p || tr.Percent != pct {
			t.Errorf("%q: %+v", s, *tr)
		}
	}
	step("Найдено Git [Git.Git] Версия 2.2", PhaseStart, -1)
	step("Лицензия: см. https://example.com/eula для сведений", PhaseStart, -1)
	step("Скачивание https://github.com/git/x.exe", PhaseDownload, -1)
	step("  ██████▒▒▒▒  32.0 MB / 64.0 MB", PhaseDownload, 50)
	step("Хэш установщика успешно проверен", PhaseVerify, -1)
	step("Запуск установки пакета...", PhaseInstall, -1)
	step("Установщик запросит запуск от имени администратора.", PhaseInstall, -1)
}

func TestSite(t *testing.T) {
	ru := "Найдено Git [Git.Git]\r\nВерсия: 2.52.0\r\nURL-адрес издателя: https://gitforwindows.org/pub\r\nURL-адрес службы поддержки издателя: https://x.org/help\r\n" +
		"Описание:\r\n  Домашняя страница: https://evil.example/\r\nДомашняя страница: https://gitforwindows.org/\r\nURL-адрес лицензии: https://x.org/l\r\nУстановщик:\r\n  URL-адрес установщика: https://x.org/a.exe\r\n"
	for in, want := range map[string]string{
		ru: "https://gitforwindows.org/",
		"Publisher Url: https://a.org\nLicense Url: https://b.org\n": "https://a.org",
		"Homepage: file:///c:/windows\n":                             "",
		"Homepage: http bad\n":                                       "",
		"홈페이지 https://k.org/\n":                                      "https://k.org/",
	} {
		if got := ParseSite(in); got != want {
			t.Errorf("%q: %q, нужно %q", in, got, want)
		}
	}
}

func TestCatalogLink(t *testing.T) {
	for _, c := range [][3]string{
		{"Mozilla.Firefox", "winget", "https://github.com/microsoft/winget-pkgs/tree/master/manifests/m/Mozilla/Firefox"},
		{"7zip.7zip", "winget", "https://github.com/microsoft/winget-pkgs/tree/master/manifests/7/7zip/7zip"},
		{"XP8K0HKJFRXGCK", "msstore", "https://apps.microsoft.com/detail/XP8K0HKJFRXGCK"},
		{"Any.App", "company", ""},
	} {
		if got := CatalogLink(c[0], c[1]); got != c[2] || (got != "" && safeURL(got) == "") {
			t.Errorf("%v: %q", c, got)
		}
	}
}

func TestModifiedPortable(t *testing.T) {
	r := Explain(0x8A150057)
	if r.OK || !strings.Contains(r.Message, "изменён") || strings.Contains(r.Message, "0x") {
		t.Errorf("%+v", r)
	}
}
