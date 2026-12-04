# Contact relay

The Go relay receives the CV site's **Let's talk** form and forwards messages
to Telegram. It uses the Go standard library and binds to `127.0.0.1:8787`.
Vite and nginx forward `/api/contact` to that address.

## Run locally

Copy `.env.example` to `.env` and set `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID`.
Use a test bot and chat when developing.

```bash
cd server
cp -n .env.example .env
# Edit .env before starting the relay.
( set -a; . ./.env; set +a; go run . )
```

With the relay running, open the Vite site via `pnpm dev`, or check it directly
with `curl --fail http://127.0.0.1:8787/health`. To test the HTTP and Telegram
integration locally without contacting Telegram, run `go test -race ./...`
from this directory.

## VPS setup

GitHub Actions builds a Linux amd64 executable. It uploads only that executable
outside the nginx web root, restarts `cv-contact-relay.service`, and restores
the previous executable if startup fails. On each start, the systemd unit checks
`/health` with `curl` and uses `ss` (iproute2) to verify its main process owns
the listener on `127.0.0.1:8787`. After an interrupted deploy, the next run
restores and checks the last confirmed executable before installing a new one.

Before the first push with the Go workflow, build the bootstrap executable from
this directory and copy it and `cv-contact-relay.service` to a staging directory
on the VPS. The VPS already has the `cv` account and
`/var/www/cv-server/.env`. Keep the existing dotenv file and port.

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o cv-contact-relay .
```

Run the following on the VPS as root, from the staging directory.
Keep the existing Node files and PM2 process list for rollback.

```bash
bash <<'BOOTSTRAP'
set -eu
install -o cv -g cv -m 0755 cv-contact-relay /var/www/cv-server/cv-contact-relay
install -m 0644 cv-contact-relay.service /etc/systemd/system/cv-contact-relay.service
systemctl daemon-reload
if systemctl stop pm2-cv.service &&
   systemctl restart cv-contact-relay.service &&
   systemctl enable cv-contact-relay.service &&
   systemctl disable pm2-cv.service; then
  exit 0
fi

echo 'Go cutover failed. Restoring the PM2 relay.' >&2
systemctl disable --now cv-contact-relay.service || echo 'Failed to disable or stop the Go relay.' >&2
systemctl enable --now pm2-cv.service
exit 1
BOOTSTRAP
```

For automated deploys, use `visudo -f /etc/sudoers.d/cv-contact-relay` to grant
the deploy user permission to restart this service. The existing deploy user
is `cv`.

```sudoers
cv ALL=(root) NOPASSWD: /usr/bin/systemctl restart cv-contact-relay.service
```

In the VPS boot monitor, replace the `pm2-cv.service` and `cv-contact-relay`
PM2 checks with a systemd check for `cv-contact-relay.service`. Keep the existing
HTTP and Telegram checks. Service logs are available through
`journalctl -u cv-contact-relay.service`.

## Endpoints

| Method | Path | Body | Success |
| --- | --- | --- | --- |
| POST | `/api/contact` | `{ message, contact? }` JSON | `{ "ok": true }` |
| GET | `/health` | | `{ "ok": true }` |

The relay retains the 16 KiB request limit, per-IP rate limit, CORS allowlist
and Telegram HTML escaping. Set `VITE_CONTACT_API_URL` when the browser must
use a different origin, and list the frontend origin in `ALLOWED_ORIGIN`.
