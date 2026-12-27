# Hosted workspace coverage • 3.1 core

| Work | Public candidate | Private boundary |
|---|---|---|
| Identity | Email confirmation, reset, Argon2id, personal membership, session expiry | OIDC and team administration remain private |
| Projects | Owner-only project IDs scoped by session + PostgreSQL RLS, last 20 reports per project | No shared role grants |
| Incidents | Compare two sanitized snapshots, replay SRE exports, history/export | Live scraping and schedules require private installation |
| Delivery | OCI comparisons, regional release export, CI jobs, review diff | Signing keys, registry access and provenance verification stay private |
| Kubernetes / Helm | Log investigations, diff review and offline generator | kubectl, chart execution and approved repairs stay private |
| IaC / hosts | Terraform/OpenTofu JSON, Compose snapshot, Ansible report, Linux samples | No SSH credentials, playbooks, apply or rollback on the public host |
| Regional | Yandex, Selectel, VK inventory, supported regional release exports | Hosted providers remain contract preview. Other adapters via native CLI |
| AI | Deterministic analysis. Offline browser tools linked independently | No model API key or automatic external calls. Private setup only |
| Runner | One-use export grant, scoped to project and kind, revocation and expiry | No remote shell. Team approvals and write jobs require a separate release |

Acceptance requires two accounts, distinct projects, no raw snapshot retention, rejected foreign reads, token replay denial, offline compatibility, RU/EN browser checks and restore rehearsal before rollout. Snapshot results do not prove live health.

## Using the console / Работа с кабинетом

Sign in at /console/. Use Projects to separate reports, Checks to import evidence and History to export JSON. Local WASM runs in the tab. Analyze and save transmits the selected inputs (16 KiB total), retains only the summary, and never invokes the native tools. The public API accepts POST /console/api with JSON, same Origin and X-Console: 1. See cmd/od-public/ui.js for the operations and cmd/od-public/checks_test.go for accepted inputs.

В разделе «Проекты» создайте отдельный проект, затем откройте «Проверки». Локальная кнопка WASM оставляет файлы во вкладке. Серверная кнопка передаёт до 16 КиБ и сохраняет сводку. Удалите секреты заранее. История содержит до 20 отчётов на проект. Сводка выгрузки не подтверждает доступ к облаку, подпись или состояние сервиса в реальном времени.

| Input | Example under examples/ |
|---|---|
| SRE | cloud/alert-stream.json |
| Release | cloud/release-check.json |
| OCI | cloud/image-check.json |
| Compose | cloud/compose-check.json |
| Ansible | ansible/failed.json |
| Linux | linux/incident/disk.txt |
| Yandex | JSON array with status |
| Selectel, VK | JSON array with Status (capital S) |

## One-use collector / Одноразовый сборщик

Build with go build ./cmd/od-submit from this branch. Run ./od-submit memory on Linux or ./od-submit ci sanitized.json. On the Runner page issue a matching ten-minute grant and enter it at the hidden terminal prompt after reviewing the local input and hash. A new grant revokes the previous one in that project. A grant authorizes only one successful submission. The client cannot request jobs, read history or approve changes. An export is untrusted. No persistent runner identity is established. Review the most recent 20 grant events using Status. The quota is 20 grants per account in 24 hours.

Соберите CLI из этой ветки командой go build ./cmd/od-submit. В Linux запустите ./od-submit memory, для CI используйте ./od-submit ci sanitized.json. В разделе «Сборщик» выдайте код для нужного проекта и типа проверки. После проверки файла и его хеша введите код в терминале без эха. Код действует 10 минут, до первой успешной отправки или отзыва. Файлы передаются целиком. В режиме memory передаются только MemTotal и MemAvailable. Сборщик не выполняет удалённых команд. Журнал разрешений показывает последние 20 событий, лимит выдачи — 20 за сутки на аккаунт.

Apply 001.sql, 002.sql, 003.sql in order to a new private database. For upgrades back up first and apply only missing migrations. Keep SQL, settings, keys and backups outside the web root. No database port is required. Restore using a separate database with roles provisioned and invalidate restored sessions, challenges and tickets before activation.
