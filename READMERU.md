# TURGUNOV-TECHNOLOGIES-TASK-2 — Backend «Живая Очередь» (Go)

Backend системы «Живая Очередь» на Go + Gin + Gorilla WebSocket, PostgreSQL, Redis, Docker.

## Стек
- Go 1.24.5+
- Gin (HTTP API)
- Gorilla WebSocket (real-time)
- PostgreSQL (БД)
- Redis (pub/sub)
- Docker

## Ключевые функции
- Живая очередь с расчетом ожидания
- Действия мастера: позвать, начать, отказ (своп), завершить
- Авто no-show по таймеру
- Оплата при завершении
- WebSocket события: `queue_updated`, `client_called`
- JWT авторизация для мастеров и админов
- Строгая типизация (Go structs)

## Быстрый старт (Docker)
1. Запуск сервисов:
   ```bash
   export JWT_SECRET=$(openssl rand -hex 32)
   docker compose up -d --build
   ```
2. Применить миграцию:
   ```bash
   docker compose exec -T db psql -U queue -d queue < migrations/001_init.sql
   ```
3. Добавить тестовые данные:
   ```bash
   docker compose exec -T db psql -U queue -d queue <<'SQL'
   INSERT INTO branches (name, address, working_hours) VALUES
     ('Main Branch', 'City, Street 1', '10:00-20:00');
   INSERT INTO masters (branch_id, name, status) VALUES
     (1, 'Ivan', 'active'),
     (1, 'Olga', 'active');
   SQL
   ```
4. Сервер доступен на `localhost:8080`.

## Локальная разработка
1. Задать переменные окружения (см. `env.example`).
2. Применить миграцию:
   ```bash
   psql "${DATABASE_URL}" -f migrations/001_init.sql
   ```
3. Запуск:
   ```bash
   go run ./cmd/server
   ```

## JWT токены
Генератор:
```bash
go run ./cmd/token -role=master -master-id=1 -branch-id=1
```
Админ токен:
```bash
go run ./cmd/token -role=admin
```
Передача: `Authorization: Bearer <token>`.

## API
### Публичные
- `GET /branches/{id}/masters`
- `POST /queue/join`
  ```json
  {"branch_id":1,"master_id":1,"client_name":"Alex","client_phone":"+100000000","service_duration_min":30}
  ```
- `GET /queue/status/{id}`

### Мастер (JWT)
- `GET /master/queue`
- `POST /queue/{id}/call`
- `POST /queue/{id}/start`
- `POST /queue/{id}/reject`
- `POST /queue/{id}/complete`
  ```json
  {"amount":25.00,"method":"card"}
  ```

### Админ (JWT)
- `GET /admin/stats/retention`
- `GET /admin/stats/daily?date=YYYY-MM-DD`

## WebSocket
Подключение:
- `GET /ws/branch/{id}`

События:
- `queue_updated` — payload: `{ "queue": [...] }`
- `client_called` — payload: `{ "queue_entry_id":1, "master_name":"Ivan", "position":2 }`

## Бизнес-правила
- Ожидание = сумма длительностей людей впереди в очереди.
- После вызова, если не начали за 15 минут → `no_show`.
- Отказ делает своп один раз. Второй отказ → `rejected`.
- Завершение обязательно с оплатой; обновляет `last_visit_date` клиента.
- Без SMS-интеграций.

## Модель данных (основные таблицы)
- `branches`, `masters`, `clients`, `queue_entries`, `payments`, `master_actions`

## Конфигурация
См. `env.example`:
- `DATABASE_URL`
- `REDIS_URL`
- `JWT_SECRET`
- `NO_SHOW_MINUTES`
- `CALL_TIMEOUT_CHECK_INTERVAL_SECONDS`
