# Учебный магазин 1.0.0 — Go

Тот же контракт, что у `starter/` (создание, свой заказ, отмена), на Go.
Java-проект не изменялся: он остаётся эталоном задания. Здесь другая реализация
для согласованного маршрута на Go, в раскладке `cmd/` + `internal/` + `tests/`.

Учебные токены публичные: `Bearer student-alice` и `Bearer student-bob`.
Сервер слушает только `127.0.0.1`. База в памяти, после остановки заказы исчезают.

## Среда, на которой снимались прогоны

- Windows 10.0.26300, Go 1.27.0 `windows/amd64`
- SQLite: `modernc.org/sqlite` v1.64.0 (не H2)
- Playwright Go: `github.com/mxschmitt/playwright-go` v0.6401.0
- Chromium: Chrome for Testing 156.0.8078.4 (playwright build 1248)
- Allure CLI 2.46.1

Отличие от Java-мишени, важное для защиты: CHECK срабатывает, но драйвер
возвращает `SQLITE_CONSTRAINT_CHECK` (код 275), а не SQLState 23513.
`VARCHAR(80)` в SQLite длину не ограничивает. Прямой `INSERT` названия из 81
символа проходит; HTTP его отвергает.

## Подготовка

Из этого каталога:

```bash
go mod download
go run github.com/mxschmitt/playwright-go/cmd/playwright install chromium
```

## Приложение

```bash
go run ./cmd/server
```

http://127.0.0.1:8080 — остановка Ctrl+C. Другой порт: `-port 8090` или `APP_PORT`.

## Проверки

Один и тот же вход локально и в CI: `go run ./cmd/runchecks <режим>`.

```bash
go run ./cmd/runchecks preflight
go run ./cmd/runchecks full
go run ./cmd/runchecks smoke
go run ./cmd/runchecks failure
```

- `preflight` — HTTP, пустая SQLite и заголовок страницы в Chromium. Это не зачёт.
- `full` — все тесты, в том числе UT01–UI02. Пропуск или падение дают ненулевой код.
- `smoke` — только UT02, API03 и UI01.
- `failure` — тот же full с `DEMO_FAIL=true`. Падает только `TestEnv_pipelineSignal`.
  Исходники не меняются. Следующий `full` снова без этой переменной.

Успешный `full` этой версии: `artifacts/full_1797342268962` (16 пройдено, 0 пропусков).
Контролируемое падение: `artifacts/failure_1797342304130`, exit 1.
Allure HTML лежит в `<прогон>/allure-report/index.html`.

Отдельный пакет:

```bash
go test ./internal/service -count=1
go test ./tests/api ./tests/db -count=1
go test ./tests/ui ./tests/env -count=1
```

Каждый тест поднимает свою память SQLite и свой порт. UI ждёт Playwright-локаторы,
`time.Sleep` в тестах интерфейса нет.

## Нагрузка

Во втором терминале, пока сервер запущен:

```bash
go run ./cmd/loadprobe http://127.0.0.1:8080 100 2
```

Пять прогревочных GET не входят в CSV. Дальше 2 пользователя, до 100 запросов,
пауза 100 мс, окно 30 с, таймаут запроса 3 с. Только localhost.
Последний прогон: `artifacts/load_1797342570490`.

## CI

Репозиторий: https://github.com/the-student-of-school-366/Testing_final

- `.github/workflows/ci.yml` запускается на push и pull request: полный прогон, код выхода 0.
- `.github/workflows/failure.yml` запускается вручную (`workflow_dispatch`): тот же набор с `DEMO_FAIL=true`. Job должен стать красным, артефакты всё равно сохраняются. `allow_failure` нет.
- `.gitlab-ci.yml` оставлен для runner преподавателя. На GitHub он не исполняется.

На runner ставятся Go 1.27.0, Java 21, Allure 2.46.2 и Chromium. Без Allure в PATH полный прогон краснеет даже при 16 зелёных тестах.
