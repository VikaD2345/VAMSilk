# VAMSilk

Учебный мессенджер: React-фронтенд и Go-бэкенд с PostgreSQL.

## Весь проект в Docker

Запустите Docker Desktop (Linux containers), откройте терминал в папке проекта:

```powershell
docker compose up -d --build
```

Откройте http://localhost:8080. Отдельно устанавливать Go, Node.js и PostgreSQL для этого запуска не нужно.
Compose запустит два контейнера: `app` (Go API и собранный React) и `db` (PostgreSQL).
Первый запуск скачивает образы и зависимости и может занять несколько минут.

```powershell
docker compose ps           # состояние контейнеров
docker compose logs -f app  # логи сервера, Ctrl+C завершает только просмотр
docker compose down         # остановить контейнеры, сохранить базу
docker compose up -d        # запустить снова
```

PostgreSQL хранит данные в именованном томе `postgres_data`. Команда `docker compose down -v` удалит этот том вместе с базой, поэтому для обычной остановки используйте `down` без `-v`.
Для публикации задайте свой `JWT_SECRET` через `.env` (пример — `.env.example`).
Если порт занят, измените `APP_PORT` (например, `8081`) или `DB_PORT` в `.env` и повторите запуск.
Это настройки Compose; для запуска Go напрямую переменные задаются в терминале.

Краткая памятка по Go, функциям сервера и ответам на защите: [docs/DEFENSE.md](docs/DEFENSE.md).

## Запуск

Сначала запустите PostgreSQL:

```powershell
docker compose up -d db
```

Затем запустите API в первом терминале:

```powershell
cd backend
$env:DATABASE_URL = "postgres://vamsilk:vamsilk@localhost:5432/vamsilk?sslmode=disable"
$env:JWT_SECRET = "замените-на-длинный-случайный-секрет"
go run .
```

Затем во втором терминале запустите React-приложение:

```powershell
npm install
npm run dev
```

Откройте `http://127.0.0.1:5173`, зарегистрируйте нового пользователя и войдите. Экран авторизации подключён к Go API через Vite-прокси.

Полное описание базы, маршрутов API и примеры запросов — в [backend/README.md](backend/README.md).

## Развёртывание

В проекте есть `Dockerfile`: он собирает React-интерфейс и Go API в один контейнер. Базу PostgreSQL нужно подключить как отдельный managed PostgreSQL-сервис (например, от Railway, Render, Neon или Supabase) и передать его строку подключения в `DATABASE_URL`. Задайте переменную окружения `JWT_SECRET` со случайным длинным значением.
