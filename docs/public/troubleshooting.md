# Troubleshooting

Start with `make ps` to see which container is not healthy. Then read its log with `make logs s=<service>`. The service names are `postgres`, `redis`, `rabbitmq`, `minio`, `migrate`, `backend`, `workflow` and `frontend`.

## Port already in use

Compose publishes these host ports. Change one in `.env` when another program uses it, then run `make up`.

| Variable | Default | Service |
|---|---|---|
| `FRONTEND_PORT` | 3000 | Web app |
| `BACKEND_PORT` | 8080 | API. Use a plain port number. |
| `MINIO_PORT` | 9000 | Object storage API. It listens on all interfaces. |
| `MINIO_CONSOLE_PORT` | 9001 | MinIO console, on 127.0.0.1 only |
| `POSTGRES_PORT` | 5432 | Postgres, on 127.0.0.1 only |
| `RABBITMQ_UI_PORT` | 15672 | RabbitMQ UI, on 127.0.0.1 only |

If you change `FRONTEND_PORT`, also change `FRONTEND_URL` to the same port. Sign-in compares the request host with `FRONTEND_URL`. The same rule applies to `BACKEND_PORT` and `BACKEND_URL`.

## Not enough memory

`make up` stops when Docker has less than about 6 GB of memory. The web app build needs that much. In Docker Desktop, open Settings, then Resources, then Memory. To try anyway, run `TEXAU_SKIP_MEMORY_CHECK=1 make up`. An out-of-memory build fails with a confusing error.

## Migrations fail

Run `make logs s=migrate`. The `migrate` service runs once and the backend waits for it. A failed migration leaves the app stopped on purpose. Fix the cause, then run `make up` again. If the database is damaged, restore a backup with `make restore f=backups/<file>.dump`. See [Upgrading](self-hosting.md#upgrading).

## RabbitMQ does not start

Run `make logs s=rabbitmq`. A changed `RABBITMQ_PASSWORD` in `.env` after the first start is a common cause. Set `.env` back to the original value. If you have no data to keep, run `make reset` and start again. `make reset` deletes all data.

## Images, links and uploads fail in the browser

`S3_PUBLIC_ENDPOINT` is the address your browser uses to reach MinIO. The default is `http://localhost:9000`. On a server, set it to a public URL, for example `https://files.example.com`. Then run `make up`. It must be an origin with no path.

If the browser shows a CORS error, make sure that `FRONTEND_URL` is the exact origin in the browser bar. The backend allows `FRONTEND_URL`. Add other origins to `CORS_ALLOWED_ORIGINS`, separated by commas.

## A run returns 409 RICHAPI_NOT_CONNECTED

The workspace has no verified RichAPI key. Open Integrations and add one. You can sign up at app.richapi.ai. A new account gets 100 free credits. See [RichAPI](self-hosting.md#richapi).

## I lost the admin password

Email reset works only when email is configured. Without email, use one of these two ways.

**Another admin is available.** The admin sends `POST /api/v1/admin/users/:userId/reset-password` with a body of `{"password":"..."}`. See [Sign-in](self-hosting.md#sign-in).

**You are the only admin.** Set the password hash in the database. Passwords are stored as bcrypt hashes in the `password` column of the `"User"` table. Run these commands in the install folder. Replace `NEWPASS` with a password of at least 8 characters. Replace `you@example.com` with your sign-in email in lower case.

```bash
HASH=$(docker run --rm httpd:alpine htpasswd -bnBC 10 "" 'NEWPASS' | tr -d ':\n')
docker compose exec -T postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"' <<SQL
UPDATE "User" SET password = '$HASH' WHERE email = 'you@example.com';
SQL
```

The command prints `UPDATE 1` when it worked. Sign in with the new password. The backend accepts the `$2y$` prefix that `htpasswd` writes. Sessions that were open before the change stay valid until they expire. If sign-in says too many attempts, wait for the limit to expire.

To avoid this, create a second admin account before you need it.

## Two installs on one host

The compose project is named `texau` and uses the fixed subnet `172.30.20.0/24`. A second checkout on the same host clashes with the first on both. Run only one install per host, or stop the first one with `make down`. A second install needs its own project name, subnet and ports in a `docker-compose.override.yml`.

## arm64 hosts

Published images are linux/amd64 only. On an arm64 machine, such as an Apple Silicon Mac or an ARM server, build from source with `make up`. Docker needs about 6 GB of memory for that build.
