# WM Screen Timer

- Собирайте Windows x64 в `dist/WM-Screen-Timer.exe`: `go build -ldflags "-H=windowsgui" -o ./dist/WM-Screen-Timer.exe .`.
- Перед коммитом запускайте `go test ./...` и `go vet ./...`.
- Не добавляйте в Git сборки, журналы и локальные файлы `settings.json`, `network.json` и `instance.json`. В `network.json` хранится токен управления.
- Сохраняйте русские подписи в панели и трее. При изменении порядка работы обновляйте README.
