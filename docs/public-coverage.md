# Hosted workspace coverage • 3.1 core

| Work | Public candidate | Private boundary |
|---|---|---|
| Identity | Email confirmation, reset, Argon2id, personal membership, session expiry | OIDC and team administration remain private |
| Projects | Owner-only project IDs scoped by session + PostgreSQL RLS, last 20 reports per project | Separate approval role for device plans only |
| Incidents | Compare two sanitized snapshots, replay SRE exports, history/export | Live scraping and schedules require private installation |
| Delivery | OCI comparisons, regional release export, CI jobs, review diff | Signing keys, registry access and provenance verification stay private |
| Kubernetes / Helm | Log investigations, diff review, offline generator, signed summaries from local collectors | Live collectors require an isolated Linux lab. No hosted cluster writes |
| IaC / hosts | Snapshots, approved LAB handoff and read-back for local terraform_data | No SSH, playbook, apply or rollback execution on SaaS. Only a disposable fixture may mutate |
| Regional | Yandex, Selectel, VK inventory, supported regional release exports | Hosted providers remain contract preview. Other adapters via native CLI |
| AI | Rules, project preference, approved ranking of review IDs, memory/export/erase | Runner-side Qwen, hosted adapters in contract preview. No proof of better accuracy |
| Runner | Pairing, approval inbox, signed reports, audit, expiry and revoke. Upload is a separate one-use path | No remote shell or shared credentials. Device data is not independent attestation |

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

Build with go build ./cmd/od-submit from this branch. Run ./od-submit memory on Linux or ./od-submit ci sanitized.json. On the Import page issue a matching ten-minute grant and enter it at the hidden terminal prompt after reviewing the local input and hash. A new grant revokes the previous one in that project. A grant authorizes only one successful submission. The client cannot request jobs, read history or approve changes. An export is untrusted. This one-shot import does not establish a persistent runner identity. Review the most recent 20 grant events using Status. The quota is 20 grants per account in 24 hours.

Соберите CLI из этой ветки командой go build ./cmd/od-submit. В Linux запустите ./od-submit memory, для CI используйте ./od-submit ci sanitized.json. В разделе «Сборщик» выдайте код для нужного проекта и типа проверки. После проверки файла и его хеша введите код в терминале без эха. Код действует 10 минут, до первой успешной отправки или отзыва. Файлы передаются целиком. В режиме memory передаются только MemTotal и MemAvailable. Сборщик не выполняет удалённых команд. Журнал разрешений показывает последние 20 событий, лимит выдачи — 20 за сутки на аккаунт.

Apply 001.sql, 002.sql, 003.sql, 004.sql, 005.sql in order to a new private database. For upgrades back up first and apply only missing migrations. Keep SQL, settings, keys and backups outside the web root. No database port is required. Restore using a separate database with roles provisioned and invalidate restored sessions, challenges tickets and device links before activation.

## Devices / Исполнители

Build from this branch with `go build ./cmd/od-runner`. Use a private terminal with an unlocked OS keyring. In your verified account select a project and issue a pairing code. Within ten minutes run `./od-runner enroll` and enter the code at the hidden prompt. Start `./od-runner run` in the foreground. Compare the public key in the console and terminal before requesting a probe. No inbound port is required. Stop with Ctrl+C. Restart manually after a network failure. One local identity per keyring, one runner per project.

A second verified account shares its ID from Approvals. Assign this reviewer, prepare a plan, compare project, device, operation and SHA-256 independently, then approve from the second account. A plan lasts five minutes. Refresh to see the result and events. In normal polling mode only OS/architecture and, with explicit Linux `run --memory`, available memory percentage are supported. A signed report identifies the device, not the truth of its measurements. No infrastructure access, general shell, mutations, rollback or vault access. Cancellation cannot recall an already delivered observation. Disconnect on the server before local `./od-runner forget`. Pair again after seven days or credential reset. Treat codes as secrets and never paste them into messages.

Соберите клиент из этой ветки командой `go build ./cmd/od-runner`. В проекте получите одноразовый код и введите его в скрытом приглашении `./od-runner enroll` за 10 минут. Нужна разблокированная системная связка ключей. Запустите `./od-runner run`, сверьте открытый ключ. Для процента доступной памяти Linux нужен явный флаг `--memory`. В обычном режиме без него доступна только проверка ОС и архитектуры.

Назначьте согласующего по ID из раздела согласований второго подтверждённого аккаунта. Создайте план. Согласующий сверяет проект, устройство, операцию и SHA-256 и подтверждает запрос за пять минут. Доступа к истории проекта у него нет. Обновите статус для просмотра результата и журнала. После остановки или ошибки сети клиент запускают вручную. Для отзыва отключите устройство в кабинете, затем удалите локальный ключ через `./od-runner forget`. Через семь дней требуется повторная привязка. Исполнитель только читает данные. Подпись не гарантирует достоверность измерений.

## Local probe inputs / Локальные снимки

Use the runner built from this branch. Stop its normal polling loop first.
Run exactly one consumer per project. In a trusted local shell pipe one
UTF-8 JSON document up to 1 MiB to `./od-runner run --stdin=KIND`.
The enrolled machine prints the SHA-256 of the bytes it received.
Select that kind under Devices, paste the fingerprint, prepare the plan,
then have the reviewer independently check the source, target, digest,
device and account IDs before approval. The client exits after one accepted
report. A conflicting plan stops it. No path, URL, command, credential or
raw document is sent by this protocol. The digest can reveal equality
between exports. Only use inputs approved for that disclosure.

Остановите обычный цикл опроса. Для проекта оставьте один экземпляр клиента.
Передайте JSON через stdin на доверенном узле. Выберите тип проверки,
введите напечатанный SHA-256 и создайте план. Согласующий отдельно сверяет
источник, цель, идентификаторы и хеш. Исполнитель отправляет только счётчики
и служебные поля. После отчёта он завершит работу. Подлинность, полнота
и актуальность выгрузки зависят от того, кто её подготовил. Хеш позволяет
сравнивать выгрузки. Учитывайте это при выборе данных.

| KIND | Local input / Локальный источник | Counts / Счётчики |
|---|---|---|
| deployment | kubectl get deployment NAME -n NS -o json | desired, updated, ready, available. Requires observed generation match |
| helm | helm list -n NS --all -o json | deployed, failed, other for supplied page |
| compose | docker compose ps --all --format json (array only, use jq -s for NDJSON) | running excluding unhealthy, unhealthy, other |
| systemd | systemctl list-units --type=service --all --output=json | active, failed, other. Use an existing authenticated SSH session for a remote export |
| terraform | terraform show -json PLAN | create, update, delete, replace, forget |
| opentofu | tofu show -json PLAN | same counts |
| ansible | JSON callback output from an existing run | tasks, failed, unreachable, changed |
| ci | gh run view RUN_ID --json jobs | jobs, failed, cancelled, pending |

Example in a local lab / Пример на локальном стенде

```sh
kubectl --context kind-lab get deployment web -n lab -o json | ./od-runner run --stdin=deployment
```

These are observations of submitted records only. No direct SaaS connection
to the infrastructure or authorization to change it. Changes and rollback
remain exclusive to the separate self-hosted lab broker. Never run untrusted
project configurations to create an export.

## Linux local collection / Сбор на узле Linux

Build `go build ./cmd/od-runner` from develop/console-workspace. This preview
requires an unprivileged user on an isolated Linux host. The released 3.1
binary does not include it. Run `./od-runner collect KIND` for local counters
and fingerprint only. With an enrolled key use `./od-runner run --collect=KIND`
to collect once, then approve **that run's** fingerprint using the export
flow above. The broker cannot select a command, address, path or credentials.
The client starts its fixed local tool before polling. No repeated background
tool execution. Do not mix devices, use a shared working directory or rely
on these observations as a live authorization for changes.

Сбор запускается только локально от непривилегированного пользователя Linux.
Команда `./od-runner collect KIND` выводит сводку без отправки в кабинет.
Для передачи используйте `./od-runner run --collect=KIND` и согласуйте хеш
именно этого запуска. Хеш привязан к выходным данным команды. Доверие к
самому узлу и выбору лаборатории остаётся у оператора. Сервер не задаёт
команду, путь или адрес. Режим не разрешает изменение инфраструктуры.

| KIND | Fixed scope / Область |
|---|---|
| deployment, helm | Disposable kind only. Private od-kind.json from the lab workflow, one loopback endpoint with inline CA and client certificate. Namespace od-lab, Deployment or release web. Never use a production kubeconfig. |
| compose | Project odlab on the local disposable Docker host. Docker access is privileged. Do not grant it on a shared host or the SaaS VPS. |
| systemd | Local service state counters. No SSH or remote machine selection. |
| ansible | Built-in ping check on localhost with a generated playbook and ansible.posix.json callback. No external inventory. |
| terraform, opentofu | Offline collect only, inside the disposable networkless 3.1 locked-plan harness. No connected apply or remote providers. |

See [.github/workflows/device-lab.yml](../.github/workflows/device-lab.yml).
The IaC approval and rollback test uses the separate 3.1 broker with simulated
operator and approver accounts, a real saved plan and local state. It does
not constitute human consent or prove public write access. Never expose the
test broker. Normal device polling remains read-only. LAB requires a separately launched bridge.

## Disposable broker handoff / Передача лабораторного плана

Only the local Terraform and OpenTofu 3.1 fixture is supported. It changes
the input of terraform_data.probe from 8081 to 8080, then back on a new
plan. These are stored numbers, not a network service. The public API
never receives a broker URL, arguments, state, executable or credentials.
It records the action, SHA-256 of the normalized LabChange, project,
actor IDs, device, deadlines, and a device-reported state fingerprint.
The digest binds adapter, operation, scope, resource ID, serial, before
state, incident, source and saved plan. A receipt is not independent
attestation. Test accounts in CI simulate the local roles.

1. In a trusted Linux checkout build `go build -o od-runner ./cmd/od-runner`.
   Pair that device, assign a separate verified approver and stop polling.
2. Keep the 3.1 broker inside the isolated disposable lab. Use the
   device-lab workflow's locked tools directory, networkless container
   and OD_PANEL_REQUIRED=1. The Linux host relay is `python3 scripts/device_bridge.py`.
   Connect the lab stdout to relay stdin and relay stdout to lab stdin
   through private pipes. No TTY on the container. Run the relay from a
   terminal with the keyring available. Never mount the keyring in the lab.
3. For each OD_REQUEST the host prints a digest on /dev/tty. Check the
   operation, target, device and project. In Devices select the exact
   LAB operation and copy that digest. The second account verifies the
   same digest independently before approval. Then enter the digest and
   the trusted reviewer's account ID at the local prompt. Local broker
   checks and a one-use lease are still required. Respond before the
   local one-minute deadline. Repeat independently for rollback.
4. If cancelled after dispatch or disconnected, inspect the broker and
   state before retrying. No automatic retry or rollback. The UI can only
   show the last signed report and audit metadata.

В режиме LAB кабинет передаёт допуск к одному конкретному локальному
плану. Для каждой операции требуется отдельный план и согласование.
Сверьте хеш, проект и устройство локально. После согласования в кабинете
введите полный хеш и ID согласующего в терминале узла. Локальный брокер
повторно проверяет состояние и одноразовый допуск. Если ответ потерян,
проверьте журнал и состояние на узле. Отмена после выдачи допуска не
останавливает локальное выполнение. Удалённое управление production
отсутствует. Изменяется только число в изолированном тестовом состоянии.

## Project AI and memory / AI и память проекта

Apply migration 005.sql after 004.sql, using the migration owner and a
tested backup. Require RLS on od_advice and a non-owner runtime role.
On Windows the service opens the bounded database pool before listening.
Allow up to 90 seconds for that step. Keep the existing reports and
device journal separate from saved observations.

1. Choose a named project, review a Git diff and open AI. Rules always run.
   Save an observation explicitly to keep the catalog IDs and time. Only
   the owner can read, download or delete these observations. The newest
   ten are kept until deleted or displaced. Clearing history is separate.
   Memory is never an approval, current evidence or automatic prompt.
2. Select Qwen, GigaChat or YandexGPT for that project. A change drops
   outstanding model plans, but cannot undo a request already sent.
   Configure a paired runner and a separate verified approver. Stop the
   regular poller before approval. Ranking requires 2–10 distinct rule IDs
   in the most recent review. Verify IDs and hash, opt in once and submit.
3. After approval run the command displayed by AI on the enrolled machine.
   Qwen uses only http://127.0.0.1:18089/v1 with alias od-pilot. The operator
   is responsible for loading the correct model. No remote fallback.
   Hosted preview requires --share-ids and OD_AI_PROJECT matching the local
   enrollment. Inject OPENDEVOPS_GIGACHAT_ACCESS or OPENDEVOPS_YC_IAM plus
   OPENDEVOPS_YC_FOLDER from the device's isolated project environment.
   Never store tokens in the browser, terminal history or project files.
   Hosted calls may cost money. No provider credentials are configured by
   this deployment. Only fixed HTTPS endpoints are supported.
4. One attempt per approval, 25 s model timeout, 32 output tokens, no
   retries. Only catalog IDs and static titles enter the ranking prompt.
   A suggestion must match an input ID. Otherwise the rules remain
   authoritative. Look for suggestion=ID or rules:reason under Agents.
   A signed device report is not proof of model quality or identity.

Выберите именованный проект и проверьте Git diff. В разделе AI вручную
сохраните наблюдение, если хотите оставить ID правил и время. Владелец
может выгрузить JSON и очистить память. В ней до десяти наблюдений,
история отчётов очищается отдельно. Другой аккаунт видит только данные
запроса, который ему назначен для согласования.

По умолчанию работают правила. Для ранжирования выберите модель, остановите
обычный опрос, сверьте ID и хеш, разрешите один запрос. После независимого
согласования выполните показанную команду на подключённом узле. Ключи
провайдеров остаются на узле. Внешние сервисы доступны в режиме preview и
могут тарифицироваться. Результат в разделе агентов. Ответ вне списка ID
отклоняется, модель не может запускать операции.

## Windows disposable Terraform exercise / Лаборатория Windows

Use a private checkout of develop/console-workspace, a non-administrator
Windows x64 terminal, Python 3.12 and Go as specified in go.mod. Download
[Terraform 1.12.2](https://releases.hashicorp.com/terraform/1.12.2/terraform_1.12.2_windows_amd64.zip)
from HashiCorp. Verify the archive against the official SHA256SUMS
(`0a1565ace9da37c2778868c2e97452d8fc25e40e530bafbbab97231e69b0a201`)
and extract terraform.exe to dist/native/. The fixture also pins the
executable hash. Do not copy any account settings into this directory.

```powershell
go build -o dist/opendevops.exe ./cmd/opendevops
go build -o dist/od-runner.exe ./cmd/od-runner
.\dist\od-runner.exe enroll
python -B scripts/native_lab.py
```

Pair once under Agents, assign a second verified reviewer, and stop any
regular poller. Do not run enroll again for an already paired keyring.
The script creates a temporary local terraform_data.probe with input 8081.
The local test broker uses synthetic operator and approver roles. For
each step select the matching Terraform LAB operation in the project,
enter the manifest SHA-256 printed on the terminal and prepare the plan.
The reviewer must compare the project, device, operation and fingerprint
before confirming. The terminal owner must then enter that same hash and
the reviewer UUID separated by a space. Refresh status to compare the
read-back fingerprint. Repeat for rollback with the new manifest. If the
local broker lease expires, stop and inspect status. Never reuse approvals.
A sandbox is temporary and is discarded on exit, including on failure.
A missing receipt is not a successful rollback.

Запускайте только в закрытой рабочей копии без прав администратора.
На вкладке агентов назначьте второго подтверждённого пользователя.
Сверьте отпечаток, проект, устройство и направление изменения. После
согласования введите в терминале хеш и ID согласующего через пробел.
Обновите статус. Для возврата к 8081 повторите с новым хешем и отдельным
согласованием. Это изменение числа во временном локальном состоянии.
Веб-сервер не получает путь к исполняемому файлу, ключ или данные state.
Terraform работает со встроенным ресурсом, без загрузки провайдеров,
с отключённым checkpoint. Сетевая изоляция Windows на уровне ОС не
гарантируется. Для изоляции на уровне ОС используйте Linux-стенд выше.

## Runner • подключение своих целей / connecting your targets

[ZIP via GitHub sign-in](https://github.com/sugarisbad/OpenDevOps/actions/runs/52111429124/artifacts/17977031494) · [build log](https://github.com/sugarisbad/OpenDevOps/actions/runs/52111429124/job/161135116459). 30 days / 30 дней. Unsigned preview / без подписи издателя. ZIP SHA-256 `52efec3f933e8febc4fe4d1a860213a76e1ccce2a51f5e00d13ebc3bac6267c6`.

```text
299c1c5c8c5cfdb0d45d21cc1a451104b4adf240fa3b249fd77d14be3f05d02c  od-runner-darwin-amd64
3eb54398071e4872214cb8a18a246afba4698c518c01758926f28015e8b3a229  od-runner-darwin-arm64
de792ffd7bd642094b6fea89e6d1bddc2030439d21fc26dac16c4a52797ca6b7  od-runner-linux-amd64
f8eb9c2ecc6097c0ca67fa837c74c3c08df7ab3e50e9dab3c539fa19da5b8b46  od-runner-linux-arm64
6a7c01e870beca324b589c36f7b99e2ba1b4f6cdc6e5eb6f0446d2fea9589277  od-runner-windows-amd64.exe
fd12bd2cb4d66085be081de8d3611f7fe12515c49b808ef07d5dd6139f5d4cb8  od-runner-windows-arm64.exe
```

Сверьте ZIP и нужный файл до запуска. Verify both before running. Windows PowerShell: `Get-FileHash .\od-runner-windows-amd64.exe -Algorithm SHA256`. Linux: `sha256sum -c SHA256SUMS`. macOS: `shasum -a 256 -c SHA256SUMS`. Rename the matching binary to od-runner (.exe on Windows), chmod +x on Unix. Не отключайте Gatekeeper или SmartScreen. If blocked or expired, build locally with the Go toolchain from go.mod in a fresh directory:

```sh
git clone https://github.com/sugarisbad/OpenDevOps.git od-runner-src
cd od-runner-src
git checkout --detach e0e4ea30b76d27fe4ab2b4dcfeca0728fadfda9f
go build -mod=readonly -trimpath -buildvcs=false -ldflags "-s -w" ./cmd/od-runner
```

Выберите проект → исполнители → получите код привязки → введите его в терминале после enroll. Нужен системный keyring, в Linux сессия Secret Service. Назначьте второго пользователя по ID. Проверяйте ключ и отпечаток с владельцем по отдельному каналу. Используйте один процесс на привязку. Choose a project, pair with the code via enroll using the OS keyring, assign another account as reviewer. Verify key and target fingerprint independently. Stop other polling before watch.

```sh
./od-runner enroll
kubectl config view --minify --flatten --raw -o json | ./od-runner watch kind-odlab https://127.0.0.1:6443 shop=team-a/storefront api=team-b/orders
```

Замените контекст, адрес и цели на свои. Только доверенный локальный kubeconfig с CA и клиентским сертификатом, отдельный RBAC get по resourceNames на конкретные Deployment. Вывод kubectl содержит ключ, направляйте только прямо в runner. Не используйте tee, журналы или общий терминал. Восемь целей максимум. Обновите статус через 20 секунд, запросите проверку, согласуйте со второй учётной записи, обновите результат. Для отзыва отключите устройство и выполните `./od-runner forget`.

Replace all values locally. One current context, exact HTTPS IPv4, inline mTLS only. Never log the pipe. Use a dedicated read-only identity restricted by namespace and resourceNames. The initial local GET pins each UID. No dynamic auth plugins, redirects, proxy or remote arguments. Only aliases and session fingerprints are advertised. Refresh after 20s, request the named check, approve independently and refresh. Each approved GET reports only four replica counts, unavailable or identity-changed. Re-plan after restart or stale inventory (60s). Revoke in the console before forget. Hardware and cluster identity remain operator assertions. No Helm access via watch, no production mutations. Existing LAB handoffs remain separate. Russian hosted adapters remain contract previews.
