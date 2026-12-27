# OpenDevOps 3.1.0 roadmap / Дорожная карта

[English](docs/operations.md) · [Русский](docs/operations.ru.md) · [Features](docs/features.md) · [Возможности](docs/features.ru.md) · [History](CHANGELOG.md)

## Delivered and tested / Реализовано и проверено

| Stage | Delivery | Evidence and limits |
|---|---|---|
| 1. Console / Панель | RU/EN workspace, incident evidence, audit, trace and reports | Chrome desktop/mobile and offline WASM. Public demos have no privileged backend. Публичные сценарии работают без доступа к инфраструктуре. |
| 2. Accounts / Учётные записи | PostgreSQL, invitation, Argon2id, email verification, reset and scoped roles | TLS mail fixtures and Mailpit. Проверена локальная почта, внешняя требует отдельного испытания. |
| 3. Boundaries / Изоляция | Per-environment database, member controls, legacy HMAC import, encrypted vault | Foreign cookie, replay, stale state and key rotation tests. Нет общей БД для всех проектов. |
| 4. Execution / Исполнение | Kubernetes, Helm, Compose, Terraform, OpenTofu and Ansible adapters, read-only SSH | Disposable CI labs with independent authorization per operation. На рабочих средах исполнение из панели отключено. |
| 5. Advice / Рекомендации | Optional model review, advisory memory, SRE and signed release evidence | Rules remain the default. Модель не улучшила точность на контрольной выборке. |
| 6. Operations / Эксплуатация | Linux Compose preview, private TLS, schema 5, readiness, restore drills, release checks | One broker per scope. Проверены отказ второй копии, потеря БД, восстановление и лабораторный откат. |

## What comes next / Что осталось

1. **Recovery at scale / Восстановление под нагрузкой.** Test longer mixed workloads, queue saturation, multi-project contention, supervised restart and restore times. The current 8-client, 24-request history probe measures handler latency only. Не использовать эти замеры для расчёта промышленной мощности.
2. **High availability / Отказоустойчивость.** Prove fencing under partition and failover before allowing more than one active broker. Сейчас отказ БД требует проверки и перезапуска.
3. **External qualification / Проверка внешних систем.** Only with an approved sandbox, test real SMTP, corporate identity revocation and hosted provider contracts. Облачные испытания отложены по решению владельца. Импорт и TLS-имитаторы не подтверждают работу в аккаунте.
4. **Model value / Ценность моделей.** Compare a new sealed sample, abstention, wrong suggestions, cost and latency before changing defaults. Сохранить проверку доказательств и запрет на самоодобрение.

There is no committed date for these items. Production writes, an unrestricted shell and automatic database downgrade are outside the preview. Имеющиеся команды нативного CLI могут выполнять реальные действия с правами оператора. Ограничения лаборатории относятся к брокеру.

## Evidence / Подтверждения

[Private installation tests](docs/agent-3.md#private-installation-verification-matrix) · [Regional contracts](docs/regional.md#self-hosted-contract-review) · [Migration](docs/migration.md) · [Security](SECURITY.md) · [Archive of the 2.9 plan](docs/agent-plan.md)
