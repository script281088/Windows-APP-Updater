# Сборка для Windows x64

Понадобятся Linux или WSL, Go 1.26 или новее, NSIS и binutils для MinGW. Библиотеки лежат в `third_party`, поэтому сеть при сборке не нужна.

## Команды

```sh
sudo apt install nsis binutils-mingw-w64-x86-64
./build.sh
```

Сценарий запускает тесты, собирает программу и установщик. Результат появится в `dist`:

| Файл | Назначение |
| --- | --- |
| `WindowsAppUpdater.exe` | Программа |
| `Windows-APP-Updater-1.1.1-Setup-x64.exe` | Установщик |
| `SHA256SUMS.txt` | Контрольная сумма установщика |

Контрольная сумма вашей сборки будет отличаться от опубликованной.

Тихая установка: `Windows-APP-Updater-1.1.1-Setup-x64.exe /S`.

## Навигация по коду

| Файлы | Назначение |
| --- | --- |
| `app.go` | Проверка, очередь обновлений и состояние |
| `parse.go`, `links.go` | Вывод winget, коды ошибок и ссылки |
| `components_windows.go` | Установка winget и WebView2 |
| `window_windows.go` | Окно, темы и буфер обмена |
| `serve.go` | Запасной показ интерфейса через Edge |
| `ui/index.html` | Интерфейс |
| `installer/setup.nsi` | Установка, удаление и темы мастера |
| `parse_test.go` | Тесты разбора вывода winget |
