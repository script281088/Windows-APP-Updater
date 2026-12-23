package main

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Package — одна строка из таблицы `winget upgrade`.
type Package struct {
	ID        string
	Name      string
	Version   string
	Available string
	Source    string
	// Explicit: пакет из второй таблицы winget. `winget upgrade --all` его
	// пропускает, обновить можно только по имени.
	Explicit bool
}

const ellipsis = "…"

// lastFrame убирает кадры индикатора, которые winget перерисовывает через \r.
func lastFrame(line string) string {
	line = strings.TrimRight(line, "\r\n ")
	if i := strings.LastIndexByte(line, '\r'); i >= 0 {
		line = line[i+1:]
	}
	return strings.TrimPrefix(line, "\ufeff")
}

func isWide(r rune) bool {
	return r >= 0x1100 && (r <= 0x115F ||
		(r >= 0x2E80 && r <= 0xA4CF) || (r >= 0xAC00 && r <= 0xD7A3) ||
		(r >= 0xF900 && r <= 0xFAFF) || (r >= 0xFE30 && r <= 0xFE6F) ||
		(r >= 0xFF00 && r <= 0xFF60) || (r >= 0xFFE0 && r <= 0xFFE6) ||
		(r >= 0x1F300 && r <= 0x1FAFF) || (r >= 0x20000 && r <= 0x3FFFD))
}

// cells раскладывает строку по экранным колонкам: winget выравнивает таблицу
// по ширине на экране, а не по числу символов.
func cells(s string) []string {
	var out []string
	for _, r := range s {
		if (unicode.Is(unicode.Mn, r) || r == 0x200D || r == 0xFE0F) && len(out) > 0 {
			out[len(out)-1] += string(r)
			continue
		}
		out = append(out, string(r))
		if isWide(r) {
			out = append(out, "")
		}
	}
	return out
}

func isRule(s string) bool {
	return len(s) >= 10 && strings.Trim(s, "-") == ""
}

// ParseUpgrades читает вывод `winget upgrade`. Заголовки таблицы переведены на
// язык системы, поэтому опираемся на положение колонок, а не на слова.
func ParseUpgrades(out string) []Package {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		lines = append(lines, lastFrame(l))
	}
	var res []Package
	table := 0
	for i := 1; i < len(lines); i++ {
		if !isRule(lines[i]) {
			continue
		}
		width := len(lines[i])
		header := cells(lines[i-1])
		var rows [][]string
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "" || (j+1 < len(lines) && isRule(lines[j+1])) {
				break
			}
			rows = append(rows, cells(lines[j]))
		}
		starts := columnStarts(header, rows, width)
		if len(starts) < 4 {
			continue
		}
		for _, row := range rows {
			p, ok := readRow(row, starts)
			if !ok {
				// После таблицы идёт итоговая фраза («Доступно обновлений: 5»).
				break
			}
			p.Explicit = table > 0
			res = append(res, p)
		}
		table++
	}
	return res
}

func columnStarts(header []string, rows [][]string, width int) []int {
	var starts []int
	for i, c := range header {
		if c == " " || c == "" || (i > 0 && header[i-1] != " ") {
			continue
		}
		// Заголовок может состоять из двух слов. Настоящая граница колонки
		// есть и в первой строке данных: перед ней пробел, после неё значение.
		if len(rows) > 0 && i > 0 && (i >= len(rows[0]) || rows[0][i-1] != " " || rows[0][i] == " ") {
			continue
		}
		starts = append(starts, i)
	}
	if len(starts) <= 5 {
		return starts
	}
	// Лишние границы внутри заголовков отсекаем по остальным строкам.
	var kept []int
	for _, s := range starts {
		good := true
		for _, r := range rows[:max(1, len(rows)-1)] {
			if s > 0 && s-1 < len(r) && r[s-1] != " " {
				good = false
			}
		}
		if good {
			kept = append(kept, s)
		}
	}
	return kept
}

func readRow(row []string, starts []int) (Package, bool) {
	var f []string
	for k, s := range starts {
		if s >= len(row) {
			f = append(f, "")
			continue
		}
		if s > 0 && row[s-1] != " " && row[s-1] != "" {
			return Package{}, false
		}
		e := len(row)
		if k+1 < len(starts) && starts[k+1] < e {
			e = starts[k+1]
		}
		f = append(f, strings.TrimSpace(strings.Join(row[s:e], "")))
	}
	p := Package{Name: f[0], ID: f[1], Version: f[2], Available: f[3]}
	if len(f) > 4 {
		p.Source = f[4]
	}
	if p.ID == "" || p.Available == "" || strings.ContainsAny(p.ID, " \t") || strings.Contains(p.Source, " ") {
		return Package{}, false
	}
	return p, true
}

// Phase — что winget делает с пакетом прямо сейчас.
type Phase int

const (
	PhaseStart Phase = iota
	PhaseDownload
	PhaseVerify
	PhaseInstall
)

var (
	rePercent = regexp.MustCompile(`(\d{1,3})\s?%`)
	reBytes   = regexp.MustCompile(`([\d.,]+)\s*([KMG]?B)\s*/\s*([\d.,]+)\s*([KMG]?B)`)
	reURL     = regexp.MustCompile(`https?://`)
)

// Tracker определяет фазу по порядку строк, не завися от языка winget:
// ссылка на файл → хеш проверен → установка.
type Tracker struct {
	Phase   Phase
	Percent int // -1, если winget не сообщает процент
}

func NewTracker() *Tracker { return &Tracker{Percent: -1} }

// Feed принимает очередной фрагмент (до \r или \n) и сообщает, изменилось ли что-то.
func (t *Tracker) Feed(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || strings.Trim(s, `-\|/`) == "" {
		return false
	}
	old := *t
	if p, ok := progressOf(s); ok {
		if t.Phase <= PhaseDownload {
			t.Phase = PhaseDownload
			t.Percent = p
		}
		return *t != old
	}
	switch {
	case t.Phase == PhaseStart && isDownloadLine(s):
		t.Phase = PhaseDownload
	case t.Phase == PhaseDownload && !isDownloadLine(s):
		t.Phase, t.Percent = PhaseVerify, -1
	case t.Phase == PhaseVerify:
		t.Phase = PhaseInstall
	}
	return *t != old
}

// isDownloadLine: ссылка стоит в конце строки («Скачивание https://…»).
// В лицензионном тексте ссылки обычно окружены словами.
func isDownloadLine(s string) bool {
	loc := reURL.FindStringIndex(s)
	return loc != nil && !strings.ContainsAny(s[loc[0]:], " \t") && len(strings.Fields(s[:loc[0]])) <= 4
}

func progressOf(s string) (int, bool) {
	if m := reBytes.FindStringSubmatch(s); m != nil {
		a, b := toBytes(m[1], m[2]), toBytes(m[3], m[4])
		if b > 0 {
			return clampPct(int(a * 100 / b)), true
		}
	}
	if strings.ContainsAny(s, "█▒▏▎▍▌▋▊▉") {
		if m := rePercent.FindStringSubmatch(s); m != nil {
			n, _ := strconv.Atoi(m[1])
			return clampPct(n), true
		}
		return -1, true
	}
	return 0, false
}

func clampPct(n int) int { return min(100, max(0, n)) }

func toBytes(num, unit string) float64 {
	v, _ := strconv.ParseFloat(strings.ReplaceAll(num, ",", "."), 64)
	switch unit {
	case "KB":
		v *= 1 << 10
	case "MB":
		v *= 1 << 20
	case "GB":
		v *= 1 << 30
	}
	return v
}

// Outcome переводит код выхода winget в понятный результат.
type Outcome struct {
	OK      bool
	Reboot  bool
	Message string
}

// codeModified: файл портативного приложения не совпал с тем, что ставил winget.
// Так бывает после `deno upgrade` и подобных команд. Обходится ключом --force.
const codeModified = 0x8A150057

var failures = map[uint32]string{
	0x8A150002:   "Установленная версия winget устарела. Обновите «Установщик приложения» в Microsoft Store.",
	0x8A150008:   "Не удалось скачать установщик. Проверьте интернет и повторите.",
	0x8A150010:   "Нет установщика, подходящего для этого компьютера.",
	0x8A150011:   "Файл не совпал с контрольной суммой winget. Каталог, вероятно, ещё не обновился: попробуйте позже.",
	0x8A150014:   "winget не нашёл это приложение в каталоге.",
	0x8A150019:   "Нужны права администратора. Перезапустите программу от администратора в настройках.",
	0x8A15002B:   "Новая версия ставится другим типом установщика. Удалите приложение и установите заново.",
	0x8A15002D:   "Установщик не прошёл проверку безопасности.",
	0x8A15004F:   "Уже стоит такая же или более новая версия.",
	0x8A150056:   "Этот установщик не работает от администратора. Запустите программу обычным способом.",
	codeModified: "Файл приложения изменён после установки, поэтому winget его не заменяет. Возможно, приложение обновилось само.",
	0x8A150068:   "Версия закреплена командой winget pin. Снимите закрепление, чтобы обновить.",
	0x8A15006D:   "Служба установки занята. Попробуйте позже.",
	0x8A150101:   "Приложение открыто. Закройте его и повторите.",
	0x8A150102:   "Идёт другая установка. Дождитесь её окончания и повторите.",
	0x8A150103:   "Файлы приложения заняты. Закройте его и повторите.",
	0x8A150104:   "Не хватает компонента, который требуется приложению.",
	0x8A150105:   "На диске не хватает места.",
	0x8A150106:   "Не хватает памяти. Закройте лишние программы и повторите.",
	0x8A150107:   "Нет подключения к интернету.",
	0x8A15010A:   "Сначала перезагрузите компьютер, затем повторите.",
	0x8A15010C:   "Установка отменена.",
	0x8A15010D:   "Уже установлена другая версия приложения.",
	0x8A15010E:   "Уже стоит более новая версия.",
	0x8A15010F:   "Установку запрещает политика организации.",
	0x8A150110:   "Не удалось установить зависимости приложения.",
	0x8A150111:   "Приложение занято другой программой. Закройте её и повторите.",
	0x8A150113:   "Приложение не поддерживает эту систему.",
	0x8A150114:   "Установщик не умеет обновлять. Удалите приложение и установите заново.",
	0x800704C7:   "Установка отменена в запросе прав администратора.",
	0x80072EE7:   "Нет подключения к интернету.",
}

func Explain(code uint32) Outcome {
	switch code {
	case 0:
		return Outcome{OK: true}
	case 0x8A150109, 0x8A15010B:
		return Outcome{OK: true, Reboot: true}
	}
	if m, ok := failures[code]; ok {
		return Outcome{Message: m}
	}
	return Outcome{Message: "Установщик завершился с ошибкой. Подробности в журнале, код 0x" + strings.ToUpper(strconv.FormatUint(uint64(code), 16)) + "."}
}
