# VAMSilk

Учебный мессенджер. React-интерфейс и три Go-сервиса: gateway, auth и messages. Данные лежат в PostgreSQL, у каждого сервиса своя база.

Браузер открывает только gateway. Он отдаёт собранный сайт и пересылает `/api/auth/*`, `/api/me` и `/api/users` в auth, а `/api/messages` в messages. Auth выпускает JWT. Messages проверяет этот токен и перед отправкой спрашивает auth, есть ли такой получатель. Сервисы не читают таблицы друг друга.

## Весь проект в Docker

Запустите Docker Desktop (Linux containers) и в папке проекта выполните:

```powershell
docker compose up -d --build
```

Откройте http://localhost:8080. Отдельно ставить Go, Node.js и PostgreSQL не нужно.
Первый запуск скачивает образы и может занять несколько минут. Если в старой базе `vamsilk` уже были пользователи и сообщения, одноразовая команда `split-legacy` перенесёт их в `vamsilk_auth` и `vamsilk_messages`.

```powershell
docker compose ps
docker compose logs -f gateway
docker compose down
docker compose up -d
```

`docker compose down` сохраняет том `postgres_data`. `docker compose down -v` удаляет его вместе с базой.

Перед публикацией задайте свои секреты в `.env` (образец — `.env.example`): `JWT_SECRET`, `INTERNAL_TOKEN` и `APP_ENV=production`.

## Сайт, который открывается не только на этом компьютере

На машине, которая всегда включена и где установлен Docker:

1. Скопируйте проект на эту машину.
2. В `.env` запишите длинные случайные `JWT_SECRET` и `INTERNAL_TOKEN`, строку `APP_ENV=production` и `APP_PORT=80`.
3. Откройте входящий порт 80.
4. Запустите `docker compose up -d --build`.

Сайт будет доступен по адресу этой машины, например `http://203.0.113.10`.

Если есть домен, направьте его на машину, добавьте в `.env` строку `SITE_ADDRESS=vamsilk.example.com` и запустите:

```powershell
docker compose --profile https up -d --build
```

Caddy получит сертификат и откроет сайт по `https://vamsilk.example.com`. Пока домен указывает на машину и Docker запущен, сайт открывается откуда угодно.

Локальная разработка интерфейса по-прежнему отдельная: `npm install`, затем `npm run dev`, и страница `http://127.0.0.1:5173`. Vite проксирует `/api` на gateway `http://localhost:8080`.

Подробности по базам и маршрутам — в [backend/README.md](backend/README.md). Памятка для защиты — в [docs/DEFENSE.md](docs/DEFENSE.md).
