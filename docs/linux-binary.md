# Linux binary deployment

Ovumcy ships as a single static Go binary: templates, CSS, JavaScript and the
SQL migrations are embedded at build time, and SQLite is compiled in (pure Go,
no CGO). Nothing else is needed beside the file except a writable database
path.

## Download

Every push to `main` publishes two archives on the workflow run's **Artifacts**:

| archive | platform |
| --- | --- |
| `ovumcy-linux-amd64.tar.gz` | x86-64 servers, most VPS |
| `ovumcy-linux-arm64.tar.gz` | ARM64 servers, Raspberry Pi 4/5 |

Each archive contains the `ovumcy` binary, `LICENSE` and this file. A
`.sha256` checksum is published beside each archive.

## Install

```sh
tar -xzf ovumcy-linux-amd64.tar.gz -C /opt/ovumcy
cd /opt/ovumcy
sudo mkdir -p /opt/ovumcy/fence
sudo useradd --system --home /opt/ovumcy --shell /usr/sbin/nologin ovumcy
sudo chown -R ovumcy:ovumcy /opt/ovumcy
```

The binary reads its configuration from the environment. The minimum for a
local SQLite deployment behind an HTTPS reverse proxy:

```sh
sudo -u ovumcy env \
  SECRET_KEY="$(openssl rand -hex 32)" \
  DB_DRIVER=sqlite \
  DB_PATH=/opt/ovumcy/ovumcy.db \
  CALENDAR_FEED_FENCE_PATH=/opt/ovumcy/fence/calendar-feed \
  PORT=8080 \
  COOKIE_SECURE=true \
  ./ovumcy
```

`CALENDAR_FEED_FENCE_PATH` is required: it names a writable file **outside**
the database backup directory, and the binary refuses to start without it
(the refusal names the variable). `SECRET_KEY` must be at least 32 random
characters and must be backed up separately from the database: rotating it
disarms every calendar feed link.
See `docs/self-hosted.md` for the complete variable list, PostgreSQL
(`DB_DRIVER=postgres` plus `DATABASE_URL`), OIDC settings and the proxy rules.

## systemd unit

```ini
[Unit]
Description=Ovumcy
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=ovumcy
WorkingDirectory=/opt/ovumcy
EnvironmentFile=/opt/ovumcy/ovumcy.env
ExecStart=/opt/ovumcy/ovumcy
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/opt/ovumcy

[Install]
WantedBy=multi-user.target
```

`sudo systemctl enable --now ovumcy`. Put the variables from above in
`/opt/ovumcy/ovumcy.env` (one `KEY=value` per line, `chmod 600`).

## Upgrade

```sh
sudo systemctl stop ovumcy
sudo -u ovumcy cp ovumcy.db ovumcy.db.bak   # SQLite only
tar -xzf ovumcy-linux-amd64.tar.gz -C /opt/ovumcy   # replaces the binary
sudo systemctl start ovumcy
```

Migrations run at boot; the log line `migrations: applied …, schema version …`
names the version reached. The health probe is `./ovumcy healthcheck`, which
the systemd unit can use as `ExecStartPost`.

## Verifying a build

```sh
sha256sum -c ovumcy-linux-amd64.tar.gz.sha256
./ovumcy version
```
