# Backend — система адаптации сотрудников

Go + PostgreSQL бэкенд. REST API `/api/v1`, Bearer-токены, opaque-сессии.

## Требования

- Go 1.27+
- PostgreSQL 17 (или Docker)
- `sqlc` — генерация репозитория (`go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`)
- `migrate` CLI — только для `make migrate-create`

## Быстрый старт

```bash
cp .env.example .env

# поднять только Postgres
docker compose up -d postgres

# применить миграции и демо-данные
make migrate
make seed

# запустить сервер
make run
```

Проверка:

```bash
curl -s localhost:8080/health
# {"db":"ok","status":"ok"}
```

## Полностью в Docker

```bash
docker compose up --build
```

Postgres доступен на `localhost:5433`, backend — на `localhost:8080`.

## Демо-администратор

Создаётся `make seed` из `ADMIN_EMAIL` / `ADMIN_PASSWORD`:

```
admin@stell-demo.example / admin123
```

Пароль — учебный, не использовать в реальной среде.

## Структура

```
cmd/api        — HTTP-сервер
cmd/migrator   — миграции (golang-migrate + embed)
cmd/seed       — идемпотентные демо-данные
internal/app   — сборка зависимостей
internal/config — конфигурация (env через pkg/config)
internal/domain — модели и доменные ошибки
internal/repository/postgres — SQL
internal/service — бизнес-логика
internal/handler/httpapi — роутер, middleware, DTO, хендлеры
migrations/    — SQL-миграции
pkg/config     — загрузчик конфигурации
pkg/logger     — slog-логгер
```

## Известные ограничения

- Реальная корпоративная почта не создаётся — только демонстрационный email.
- AI-сервис подключается по внутреннему HTTP-контракту, при его недоступности
  основной маршрут продолжает работать.
