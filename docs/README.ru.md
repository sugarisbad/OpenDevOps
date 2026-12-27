# База знаний OpenDevOps · v3.1.0

**Выберите режим** · [Браузер](../web/README.md) · [Нативный CLI](manual.ru.md) · [Частная установка, API и восстановление](operations.ru.md) · [Дорожная карта](../ROADMAP.md)

[English operations](operations.md) · [Эксплуатация на русском](operations.ru.md)


[English](README.md) · **Русский** · [На главную](../README.ru.md) · [Скачать](https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.1.0)

[Выбор задачи](#выбор-задачи) · [Настройка](#настройка) · [Диагностика](#диагностика) · [Системы](#системы) · [Изменения и CI](#изменения-и-ci) · [Справочники](#справочники) · [Проект](#проект)

**Впервые здесь?** [Разберите сбой развёртывания](../README.ru.md#попробовать-без-подключения-к-кластеру) на готовом примере. Дальше выбирайте [практическое руководство](how-to.ru.md), если нужны команды для конкретной задачи, [обзор возможностей](features.ru.md), чтобы узнать, что можно проверить, или [справочник CLI](manual.ru.md) для уточнения параметров и ограничений.

## Выбор задачи

| Ситуация | Порядок действий |
|---|---|
| Настраиваю рабочий компьютер | [Установить OpenDevOps](how-to.ru.md#установка) → [Выбрать нужные утилиты](tools.ru.md#какая-программа-нужна-для-каждой-задачи) → [Настроить подключения](connections.ru.md) |
| Создаю кластер в пустом каталоге Yandex Cloud | [Managed Kubernetes или K3s на ВМ](provision.ru.md) · [Provisioning guide](provision.md) |
| Разворачиваю приложение в Kubernetes | [Приложение, Ingress, базы данных и восстановление](platform.ru.md) · [English guide](platform.md) |
| Настраиваю доставку из Git | [CI/CD, GitOps, обновление образа и откат](delivery.ru.md) · [English guide](delivery.md) |
| Обслуживаю кластер | [Установка мониторинга, ресурсы и планирование работ](observe.ru.md) · [English guide](observe.md) |
| Готовлю облачную инфраструктуру | [Terraform и K3s для AWS, GCP, Azure, Selectel и VK Cloud](infra.ru.md) · [English guide](infra.md) |
| На дежурстве разбираю сбой релиза | [Проверить поды, события и Helm](how-to.ru.md#kubernetes-и-helm) → [Сопоставить метрики и логи](how-to.ru.md#prometheus-loki-и-grafana) → [Проверить число реплик](how-to.ru.md#инциденты-и-масштабирование) |
| Проверяю pull request | [Посмотреть изменения](manual.ru.md#review) → [Добавить предупреждения к строкам кода](how-to.ru.md#git-pr-и-ci) → [Найти сбойный шаг CI](manual.ru.md#ci) |
| Отвечаю за инфраструктуру | [Сравнить планы](how-to.ru.md#terraform-opentofu-и-ansible) → [Проверить состояние GitOps](how-to.ru.md#argo-cd-и-flux) → [Запустить проверки параллельно](manual.ru.md#team) |
| Подключаю помощника | Для чата в терминале: [выбрать модель](workflows.ru.md#подключить-свою-модель-или-openai) → [узнать, какие данные она получает](manual.ru.md#check-api). Для внешнего клиента: [настроить MCP](mcp.ru.md) → [проверить лимиты сеанса](manual.ru.md#mcp). |
| Автоматизирую релизы | [Составить чек-лист](manual.ru.md#checklist) → [Разобрать коды возврата](manual.ru.md#отчёты-и-коды-возврата) → [Проверить JSON по схеме](schema/report-v1.json) |

## Карта тем

В колонке «Русский» собраны отдельные руководства и ссылки на нужные разделы справочника. Если подробный технический разбор есть только на английском, рядом с ним указан соответствующий пример или описание команды на русском.

### Настройка

| Тема | Русский | English |
|---|---|---|
| Установка | [Платформы и проверка SHA-256](how-to.ru.md#установка) | [Platform support](support.md) · [Linux and Debian packages](linux.md) |
| Примеры, Docker и сборка из исходников | [Примеры и сборка](how-to.ru.md#как-получить-примеры) · [Файлы примеров](../examples/) | [Get the examples](how-to.md#get-the-examples) |
| Первый запуск, ключи и CI | [Мастер настройки](manual.ru.md#setup) · [Файлы и окружение](manual.ru.md#файлы-и-переменные-окружения) | [First run](setup.md) · [Headless setup](setup.md#headless-and-ci) |
| Локальные утилиты | [Поиск и пути](tools.ru.md) · [Установка утилит](install-tools.ru.md) | [Discovery and paths](tools.md) · [Install tools](install-tools.md) |
| Подключения по желанию | [`setup --connections`](connections.ru.md) · [Параметры целей](manual.ru.md#параметры-целей-и-снимки) | [Connections](connections.md) · [Access requirements](support.md#provider-requirements) |
| Обновление и ошибки | [Восстановление](how-to.ru.md#восстановление) · [Решение проблем](how-to.ru.md#решение-проблем) | [Migration and rollback](migration.md) · [Troubleshooting](troubleshooting.md) |

### Диагностика

Если источник уже известен, выберите [прямую команду](manual.ru.md#прямые-отчёты): она сразу прочитает данные. Чтобы сначала увидеть план, используйте `plan`, `team` или `incident`. Для сбора данных добавьте `--run` и введите `yes`. В чате `offline` отключает модель. Чтобы провести проверку целиком на своём компьютере, укажите также сохранённые файлы или снимки.

| Тема | Русский | English |
|---|---|---|
| Диалоги и `/do` | [Сценарии чата](workflows.ru.md) · [Команды чата](manual.ru.md#chat) | [Chat walkthroughs](workflows.md) · [Slash commands](manual.md#chat) |
| Локальные модели, OpenAI и `/agent` | [Чат и модели](how-to.ru.md#чат-и-модели) · [Режим агента](manual.ru.md#режим-агента) | [Model setup and data sharing](chat.md) · [Multi-step checks](chat.md#multi-step-investigations) |
| Сохранение и сравнение результатов | [Как продолжить расследование](how-to.ru.md#как-продолжить-расследование) · [Сеансы и сроки хранения](manual.ru.md#sessions) | [Sessions and expiry](sessions.md) |
| Планирование проверок | [План](manual.ru.md#plan) · [Каталог проверок](manual.ru.md#каталог-проверок) | [Planning](planning.md) · [Check catalog](manual.md#check-catalog) |
| Параллельные проверки, роли и лимиты | [Команда специалистов](how-to.ru.md#команда-специалистов-и-mcp) · [Параметры `team`](manual.ru.md#team) | [Specialist teams](team.md) |
| Model Context Protocol | [Подключение клиента MCP](mcp.ru.md) · [Параметры сервера](manual.ru.md#mcp) | [Connect an MCP client](mcp.md) · [Server flags and limits](manual.md#mcp) |

### Системы

| Тема | Русский | English |
|---|---|---|
| Логи и контейнеры | [Анализ логов](manual.ru.md#diagnose) · [Docker](how-to.ru.md#docker) | [`diagnose`](manual.md#diagnose) · [Docker](how-to.md#docker) |
| Kubernetes и Helm | [Проверки в кластере](how-to.ru.md#kubernetes-и-helm) · [Файлы снимков](manual.ru.md#kubernetes-и-helm) | [Live checks](how-to.md#kubernetes-and-helm) · [Snapshot files](manual.md#kubernetes-and-helm) |
| Prometheus, Loki и Grafana | [Пример](how-to.ru.md#prometheus-loki-и-grafana) · [Запросы и лимиты](manual.ru.md#телеметрия) | [Rollout correlation](observability.md) |
| Terraform, OpenTofu и Ansible | [Сравнение планов и отчёты Ansible](how-to.ru.md#terraform-opentofu-и-ansible) | [Plan comparison and check-mode reports](infrastructure.md) |
| Argo CD и Flux | [Примеры GitOps](how-to.ru.md#argo-cd-и-flux) · [Критерии готовности](manual.ru.md#gitops) | [GitOps checks and permissions](infrastructure.md#inspect-a-gitops-resource) |
| Облачные ВМ | [Инвентаризация ВМ](how-to.ru.md#облачные-вм) · [Доступ и форматы](manual.ru.md#облачные-вм) | [AWS, Google Cloud, Azure, Yandex Cloud, Selectel and VK Cloud](cloud.md) |
| Linux по SSH | [Подключение по SSH](how-to.ru.md#linux-по-ssh) · [Команды и пороги](manual.ru.md#linux-и-ssh) | [Service state, disk and resource pressure](ssh.md) |

### Изменения и CI

Сбор данных и запись подтверждаются отдельно. Для изменения числа реплик Deployment или публикации на GitHub проверьте цель и введите `approve ID` с новым идентификатором из приглашения CLI. [Подтверждение и права доступа](manual.ru.md#подтверждение-и-права-доступа)

| Тема | Русский | English |
|---|---|---|
| Нехватка реплик Deployment | [Инциденты и масштабирование](how-to.ru.md#инциденты-и-масштабирование) · [`incident`](manual.ru.md#incident) | [Replay an incident and compare results](incidents.md) |
| Масштабирование Deployment | [Диалог в чате](workflows.ru.md#изменить-число-реплик) · [`change scale`](manual.ru.md#change-scale) | [Permissions, engines and verification](changes.md) |
| Фиксация образа в Dockerfile | [Пример](how-to.ru.md#docker) · [`fix` и публикация черновика PR](manual.ru.md#fix) | [Test a patch or publish a draft PR](fixes.md) |
| Прерванная операция | [Аудит и восстановление](manual.ru.md#аудит-и-восстановление) | [Scale recovery](changes.md#3-verify-or-recover) · [Partial publication](fixes.md#interrupted-or-failed-attempts) |
| Git и GitHub Actions | [Git, PR и CI](how-to.ru.md#git-pr-и-ci) · [Чек-лист релиза](manual.ru.md#checklist) | [PR annotations, jobs and release checklists](automation.md) |

## Справочники

| Что найти | Русский | English |
|---|---|---|
| Возможности и примеры | [Обзор возможностей](features.ru.md) · [Практическое руководство](how-to.ru.md) | [Feature inventory](features.md) · [Practical guide](how-to.md) |
| Команды, флаги и ограничения | [Справочник CLI](manual.ru.md) · [Файлы и окружение](manual.ru.md#файлы-и-переменные-окружения) | [CLI reference](manual.md) · [Files and environment](manual.md#files-and-environment) |
| Автоматизация | [Отчёты и коды возврата](manual.ru.md#отчёты-и-коды-возврата) · [Схема JSON](schema/report-v1.json) | [v2 compatibility](compatibility.md) · [Reports and exit codes](manual.md#reports-and-exit-codes) |
| Срабатывания и тестовые данные | [Каталог правил](features.ru.md#каталог-правил-27-id) · [Тестовые примеры](../evaluations/cases.json) | [Rule catalog and evaluations](evaluations.md) · [First-check triage pilot](../evaluations/triage/README.md) |

## Проект

Документы проекта и шаблоны GitHub ведутся на английском языке.

- **Релизы:** [История версий и результаты тестов](../CHANGELOG.md) · [Планы](../ROADMAP.md) · [Сборка релиза](../.github/workflows/release.yml)
- **Обратная связь:** [Сообщить об ошибке](../.github/ISSUE_TEMPLATE/bug.md) · [Предложить интеграцию](../.github/ISSUE_TEMPLATE/integration.md) · [Конфиденциально сообщить об уязвимости](../SECURITY.md)
- **Участие в разработке:** [Как внести изменения](../CONTRIBUTING.md) · [Инструкции по работе с кодом](../AGENTS.md) · [Шаблон pull request](../.github/PULL_REQUEST_TEMPLATE.md) · [Проверки CI](../.github/workflows/ci.yml)
- **Сообщество:** [Управление проектом](../GOVERNANCE.md) · [Кодекс поведения](../CODE_OF_CONDUCT.md) · [Лицензия Apache 2.0](../LICENSE)

[К выбору задачи](#выбор-задачи) · [OpenDevOps на русском](../README.ru.md) · [OpenDevOps in English](../README.md)

[Yandex, Selectel, GitFlic and GitVerse](regional.md)

[Browser CLI (WebAssembly)](../web/README.md)

[Архитектура и проверка частной установки](agent-3.md)

[Архив плана 2.9](agent-plan.md)

- [Материалы бренда Open Loop](../assets/brand/README.md)
