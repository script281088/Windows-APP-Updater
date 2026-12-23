# Windows APP Updater v1.1.1

### Русский

- **Изменённые файлы.** Если файл приложения изменён после установки (ошибка winget 0x8A150057), программа объясняет причину. Так бывает, например, после `deno upgrade`.
- **Заменить всё равно.** Кнопка повторяет обновление с ключом `--force` только для выбранного приложения.
- **Перезагрузка.** Напоминание о перезагрузке не пропадает после повторного обновления.

### English

- **Modified files.** If an app file was changed after installation (winget error 0x8A150057), the program explains why. This happens, for example, after `deno upgrade`.
- **Replace anyway.** The button repeats the update with `--force` for the selected app only.
- **Restart.** The restart reminder no longer disappears after a repeated update.

## Проверка файла

Скачайте установщик и `SHA256SUMS.txt` из [выпуска v1.1.1](https://github.com/script281088/Windows-APP-Updater/releases/tag/v1.1.1). Выполните в папке с установщиком:

```powershell
Get-FileHash .\Windows-APP-Updater-1.1.1-Setup-x64.exe -Algorithm SHA256
```

Значение должно совпасть со строкой из `SHA256SUMS.txt`:

```text
cb4212e3f82f60e3c019d480fbd074df87deae8c03143516c36ce472aaeb68ca
```

## Предыдущие выпуски

**1.1.0.** Первый публичный выпуск: темы, ссылки на сайты, список «Не обновлять», установка winget и WebView2.
