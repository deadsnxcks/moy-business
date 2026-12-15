# Backend — система адаптации сотрудников

Go + PostgreSQL бэкенд. REST API `/api/v1`, Bearer-токены, opaque-сессии.

## О разработке

Проект сделан на хакатоне 06.12.2026 командой из четырёх человек. В этом
репозитории — моя часть: Go-бэкенд (API, PostgreSQL, бизнес-логика, интеграция с
AI-сервисом).

Я отвечал за архитектуру, модель данных, API-контракт, схему авторизации, правила
разблокировки маршрута, security gate и приёмку результата. Значительную часть
кода ускорял AI-агент (OpenCode): по моим постановкам и согласованным контрактам
он писал типовой код, SQL-запросы, хендлеры и тесты. Каждый блок я ревьюил,
запускал сборку, юнит-тесты и сквозные сценарии на живом API и принимал только
рабочий результат. Агент использовался как инструмент разработки — вроде
кодогенератора, но с постановкой задач, ревью и ответственностью за решениями на
мне.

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

# применить миграции и демо-данные (включая учебный контент из demo-data/)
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

## Полностью в Docker — одна команда

```bash
docker compose up --build
```

Одна команда поднимает всё: Postgres, применение миграций, импорт
`demo-data/` (уроки, тесты, PDF) и API. Повторный запуск безопасен:
миграции идемпотентны, сид не создаёт дублей и восстанавливает файлы.

После старта:
- API: `http://localhost:8080/api/v1`
- Health: `http://localhost:8080/health`
- Админ: `admin@stell-demo.example` / `admin123`
- Postgres: `localhost:5433`

Если рядом запущен AI-сервис, укажи `AI_SERVICE_URL` и `AI_INTERNAL_TOKEN` в
`.env` (по умолчанию `http://host.docker.internal:8000`). Без него остальное
работает, а чат отвечает `503 AI_UNAVAILABLE`.

## Демо-контент

`make seed` дополнительно импортирует `demo-data/manifest.json`: PDF нулевого
модуля, статьи и тесты остальных модулей. Импорт идемпотентный: существующие
уроки с тем же названием и тесты модуля повторно не создаются.

Если `demo-data/` отсутствует, создаётся только базовая структура (админ,
должность, маршрут, модули).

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
internal/app          — сборка зависимостей и HTTP-сервер
internal/config       — конфигурация (env через pkg/config)
internal/domain       — модели, ошибки, логика маршрута и прогресса
internal/repository/postgres — SQL (sqlc) и маппинг
internal/service/{auth,employee,content,file,learning,quiz,admin}
internal/handler/{router,auth,employee,content,file,learning,quiz,admin,onboarding,health,middleware,httpx}
migrations/           — SQL-миграции
demo-data/            — демонстрационные PDF, статьи и тесты
pkg/config            — загрузчик конфигурации
pkg/logger            — slog-логгер
pkg/token             — генерация и хеширование токенов
```

## Известные ограничения

- Реальная корпоративная почта не создаётся — только демонстрационный email.
- AI-сервис подключается по внутреннему HTTP-контракту
  (`PUT /internal/materials/{id}`, `POST /internal/chat`).
- При сохранении урока Go отправляет его в AI и ставит `READY` или `ERROR`.
  Если AI недоступен, урок сохраняется, обучение продолжается, а чат отвечает
  `503 AI_UNAVAILABLE`.
- `make seed` заново индексирует все уроки, поэтому запускай его после старта
  AI-сервиса.
- Идентификаторы уроков для AI — UUID из БД (не имена файлов), версия — `version`
  урока. Python-сервис должен индексировать материалы по тому ID, который
  присылает Go.
- Чат с бадди: `GET/POST /api/v1/buddy/messages`. История хранится в Go,
  allowlist источников строится на сервере.
