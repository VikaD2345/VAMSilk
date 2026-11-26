# VAMSilk backend

Три отдельных процесса. Снаружи виден только gateway: он отдаёт сайт и пересылает API. Auth и messages наружу не публикуются и не делят одну базу.

| Сервис | За что отвечает | База |
| --- | --- | --- |
| `gateway` | Сайт, `/health`, маршруты `/api/...` | нет |
| `auth` | Регистрация, вход, JWT, список пользователей | `vamsilk_auth` |
| `messages` | Личные сообщения. Перед отправкой спрашивает auth, существует ли получатель | `vamsilk_messages` |

Общие секреты `JWT_SECRET` и `INTERNAL_TOKEN` задаются обоим сервисам. Сообщения проверяют подпись токена сами. Служебный адрес `GET /internal/users/{id}` есть только у auth и закрыт заголовком `X-Internal-Token`. Gateway его не проксирует.

## Запуск

Из корня проекта:

```powershell
docker compose up -d --build
```

Сайт и API: `http://localhost:8080`.

PostgreSQL по-прежнему один контейнер `db`, но внутри две базы. Старая база `vamsilk` при первом запуске копируется в новые, если в них ещё нет строк. Порт Postgres открыт только на `127.0.0.1`.

## Методы, которые видит браузер

| Метод | Адрес | Куда уходит | Назначение |
| --- | --- | --- | --- |
| POST | `/api/auth/register` | auth | Регистрация: `username`, `displayName`, `password` |
| POST | `/api/auth/login` | auth | Вход: `username`, `password` |
| GET | `/api/me` | auth | Текущий пользователь |
| GET | `/api/users` | auth | Список пользователей |
| GET | `/api/messages?with=2` | messages | Диалог с пользователем №2 |
| POST | `/api/messages` | messages | Отправить: `recipientId`, `text` |

Пароль хранится как bcrypt-хеш. Токен живёт 24 часа и передаётся как `Authorization: Bearer <token>`.

## Публикация

На сервере с Docker в `.env` задайте длинные `JWT_SECRET` и `INTERNAL_TOKEN`, `APP_ENV=production` и `APP_PORT=80`. Затем `docker compose up -d --build`. Сайт откроется по адресу сервера.

Если есть домен, добавьте `SITE_ADDRESS=vamsilk.example.com` и запустите `docker compose --profile https up -d`. Caddy сам получит сертификат и будет проксировать gateway.

## Перенос старой SQLite-базы

Сначала поднимите Postgres (`docker compose up -d db split-legacy` из корня), затем из папки `backend`:

```powershell
$env:AUTH_DATABASE_URL = "postgres://vamsilk:vamsilk@localhost:5432/vamsilk_auth?sslmode=disable"
$env:MESSAGES_DATABASE_URL = "postgres://vamsilk:vamsilk@localhost:5432/vamsilk_messages?sslmode=disable"
go run ./cmd/migrate-sqlite
```
