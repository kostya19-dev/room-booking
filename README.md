# Room Booking

Сервис бронирования переговорных на Go и PostgreSQL: регистрация с JWT, комнаты, брони без пересечений, перенос и отмена, поиск свободных комнат на нужный интервал.

```sh
cp .env.example .env   # заполнить JWT_SECRET (от 32 символов) и POSTGRES_PASSWORD
docker compose up --build
docker compose run --rm -e ADMIN_EMAIL=admin@example.com -e ADMIN_PASSWORD=change-me-now api admin
```

API доступен на http://localhost:8080.
