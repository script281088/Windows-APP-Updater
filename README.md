# Windows APP Updater 1.1.0

**Окно для `winget upgrade` с русским интерфейсом.** Показывает, для каких приложений Windows вышли новые версии, и ставит их одной кнопкой.

[Скачать для Windows x64](https://github.com/script281088/Windows-APP-Updater/releases/latest) · [Сборка из исходников](#сборка-из-исходников) · [Лицензия MIT](LICENSE)

![Список обновлений в светлой теме](docs/light.png)

<sub>На снимках тестовые данные.</sub>

## Возможности

| В консоли | В программе |
| --- | --- |
| `winget update` | Проверка при запуске, кнопка обновления списка или **F5** |
| `winget update --all` | Кнопка **Обновить** с выбранными приложениями |
| `winget show` | Ссылка на сайт под каждым приложением: открыть или скопировать |

- Приложения ставятся по очереди. Ошибка в одном не останавливает остальные, причина указана под названием.
- Ненужное можно убрать в список **Не обновлять**.
- Если сайт приложения не указан, ссылка ведёт на его страницу в каталоге winget или Microsoft Store.
- Три темы в программе и установщике: **Как в системе**, **Светлая**, **Тёмная**. Выбор общий и сохраняется.

<details>
<summary>Тёмная тема, обновление, настройки и установщик</summary>

![Список обновлений в тёмной теме](docs/dark.png)

![Ход обновления](docs/updating.png)

![Настройки и выбор темы](docs/settings.png)

![Установщик в тёмной теме](docs/setup.png)

</details>

## Установка

1. Скачайте `Windows-APP-Updater-1.1.0-Setup-x64.exe` из [Releases](https://github.com/script281088/Windows-APP-Updater/releases/latest) и запустите.
2. Выберите тему и нажмите **Установить**. Права администратора не нужны.
3. Установщик проверит winget и WebView2. Если чего-то нет, он скачает компонент с серверов Microsoft или GitHub.

Нужна 64-разрядная Windows 10 или 11. Установщик не подписан, поэтому SmartScreen может показать предупреждение. Проверить файл можно по `SHA256SUMS.txt` из того же выпуска:

```powershell
Get-FileHash .\Windows-APP-Updater-1.1.0-Setup-x64.exe
```

Тихая установка: добавьте ключ `/S`. Прежняя версия «Обнова» заменяется автоматически, список **Не обновлять** сохраняется.

## Хранение данных

| Где | Что |
| --- | --- |
| `%LOCALAPPDATA%\Windows APP Updater\settings.json` | Список «Не обновлять» и параметры |
| `%LOCALAPPDATA%\Windows APP Updater\links.json` | Найденные сайты приложений, хранятся 30 дней |
| `%LOCALAPPDATA%\Windows APP Updater\updater.log` | Журнал winget |
| `HKCU\Software\Windows APP Updater` | Выбранная тема |

При удалении программы эти данные стираются.

## Сборка из исходников

Нужны Linux или WSL, Go 1.26 или новее, NSIS и binutils для MinGW. Библиотеки лежат в `third_party`, сеть при сборке не нужна.

```sh
sudo apt install nsis binutils-mingw-w64-x86-64
./build.sh
```

Готовые файлы появятся в `dist`.

| Файл | Назначение |
| --- | --- |
| `app.go` | Проверка, очередь обновлений, состояние |
| `parse.go`, `links.go` | Разбор вывода winget, коды ошибок, ссылки |
| `components_windows.go` | Установка winget и WebView2 |
| `window_windows.go`, `serve.go` | Окно и запасной показ через Edge |
| `ui/index.html` | Интерфейс |
| `installer/setup.nsi` | Установщик |

## Лицензия

[MIT](LICENSE). Тексты лицензий библиотек собраны в [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Поведение интерфейса подсказано примерами из каталога [Open UI](https://github.com/21ar/open-ui).

Проект независимый и не связан с Microsoft. Windows и WinGet принадлежат Microsoft.
