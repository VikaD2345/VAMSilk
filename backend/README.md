# VAMSilk backend (Go)

Небольшой REST API для мессенджера. Он хранит пользователей и личные сообщения в PostgreSQL.

## Запуск

1. Запустить PostgreSQL из корня проекта: `docker compose up -d db`.
2. Установить Go 1.22 или новее: https://go.dev/dl/
3. Открыть терминал в папке `backend` и выполнить:

```bash
go mod tidy
go run .
```

Сервер будет доступен по `http://localhost:8080`. Данные хранятся в PostgreSQL-контейнере в Docker volume `postgres_data`.

Перед публикацией обязательно задайте свой секрет:

```powershell
$env:JWT_SECRET = "длинный-случайный-секрет"
go run .
```

## Таблицы

- `users`: `id`, уникальный `username`, `display_name`, `password_hash`, дата создания.
- `messages`: отправитель, получатель, текст и дата. Внешние ключи ссылаются на `users`.

Пароли никогда не сохраняются открытым текстом: используется `bcrypt`-хеш. После входа сервер выдаёт JWT на 24 часа. Его нужно передавать в защищённые запросы: `Authorization: Bearer <token>`.

## Перенос старой SQLite-базы

Если ранее использовался файл `backend/vamsilk.db`, сначала поднимите PostgreSQL (`docker compose up -d db` из корня проекта), затем из папки `backend` выполните:

```powershell
$env:DATABASE_URL = "postgres://vamsilk:vamsilk@localhost:5432/vamsilk?sslmode=disable"
go run ./cmd/migrate-sqlite
```

Утилита переносит пользователей и сообщения, сохраняя их идентификаторы. Её можно безопасно запускать повторно: записи с уже перенесёнными идентификаторами не дублируются.

## Методы API

| Метод | Адрес | Назначение |
| --- | --- | --- |
| POST | `/api/auth/register` | Регистрация: `username`, `displayName`, `password` |
| POST | `/api/auth/login` | Вход: `username`, `password` |
| GET | `/api/me` | Текущий пользователь |
| GET | `/api/users` | Список пользователей |
| GET | `/api/messages?with=2` | Диалог с пользователем №2 |
| POST | `/api/messages` | Отправить: `recipientId`, `text` |

Пример регистрации:

```powershell
Invoke-RestMethod -Method Post http://localhost:8080/api/auth/register -ContentType 'application/json' -Body '{"username":"vika","displayName":"Вика","password":"secret67"}'
```

### Что легко рассказать на защите

1. React отвечает за экран, Go — за правила и данные.
2. При регистрации Go проверяет поля, хеширует пароль и добавляет пользователя в PostgreSQL.
3. При входе Go сравнивает хеш и выдаёт JWT; без него сообщения читать или отправлять нельзя.
4. PostgreSQL — серверная БД: несколько экземпляров приложения могут подключаться к одной базе. Для реальной отказоустойчивости используют управляемый PostgreSQL с репликами и автоматическим переключением.
