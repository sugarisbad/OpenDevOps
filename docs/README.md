# OpenDevOps knowledge base · v3.1.0

**Choose your path** · [Offline browser](../web/README.md) · [Native CLI](manual.md) · [Self-hosted setup, API and recovery](operations.md) · [Roadmap](../ROADMAP.md)

[English operations](operations.md) · [Эксплуатация на русском](operations.ru.md)


**English** · [Русский](README.ru.md) · [Project home](../README.md) · [Downloads](https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.1.0)

[Start by task](#start-by-task) · [Setup](#setup) · [Investigations](#investigations) · [Systems](#systems) · [Changes and CI](#changes-and-ci) · [Reference](#reference) · [Project](#project)

**New here?** [Replay a failed deployment](../README.md#try-it-offline) with the bundled files. For the next task, use the [practical guide](how-to.md) for commands, the [feature inventory](features.md) to check coverage or the [CLI reference](manual.md) for exact arguments and limits.

## Start by task

| I’m… | Suggested path |
|---|---|
| Setting up a workstation | [Install](how-to.md#install) → [Find the clients you need](tools.md#which-client-does-each-task-use) → [Set up connections](connections.md) |
| Starting with an empty Yandex Cloud folder | [Managed Kubernetes or K3s on VMs](provision.md) · [Создание кластера с нуля](provision.ru.md) |
| Deploying an application to Kubernetes | [Deployment, Ingress, data services and recovery](platform.md) · [Инструкция на русском](platform.ru.md) |
| Shipping an application from Git | [CI/CD, GitOps and guarded rollouts](delivery.md) · [Инструкция на русском](delivery.ru.md) |
| Operating a cluster | [Install monitoring, review capacity and plan maintenance](observe.md) · [Инструкция на русском](observe.ru.md) |
| Preparing cloud infrastructure | [Terraform and K3s for AWS, GCP, Azure, Selectel and VK Cloud](infra.md) · [Инструкция на русском](infra.ru.md) |
| On call for a failed rollout | [Inspect pods, events and Helm](planning.md#replay-a-rollout-offline) → [Match metrics and logs](observability.md) → [Check desired capacity](incidents.md) |
| Reviewing a pull request | [Review the diff](manual.md#review) → [Annotate changed lines](automation.md#annotate-a-pull-request) → [Check failed jobs](automation.md#find-failed-jobs) |
| Maintaining infrastructure | [Compare plans](infrastructure.md#compare-terraform-and-opentofu) → [Check GitOps status](infrastructure.md#inspect-a-gitops-resource) → [Run parallel checks](team.md) |
| Connecting an assistant | For terminal chat, [select a model](chat.md#use-your-own-model) → [review what it receives](chat.md#what-goes-to-the-model). For an external client, [configure MCP](mcp.md) → [check session limits](manual.md#mcp). |
| Automating releases | [Generate a checklist](automation.md#prepare-a-release) → [Interpret exit codes](manual.md#reports-and-exit-codes) → [Validate JSON reports](schema/report-v1.json) |

## Topic map

Each row links to a guide or the relevant section of a longer manual. The Russian column includes task-specific instructions for topics with an English-only technical guide.

### Setup

| Topic | English | Русский |
|---|---|---|
| Installation | [Platform support](support.md) · [Linux and Debian packages](linux.md) | [Установка и проверка SHA-256](how-to.ru.md#установка) |
| Examples, Docker image and source build | [Get the examples](how-to.md#get-the-examples) · [Sample files](../examples/) | [Примеры и сборка](how-to.ru.md#как-получить-примеры) |
| Wizard, credentials and CI runners | [First run](setup.md) · [Headless setup](setup.md#headless-and-ci) | [Мастер](manual.ru.md#setup) · [Файлы и окружение](manual.ru.md#файлы-и-переменные-окружения) |
| Local clients | [Discovery and paths](tools.md) · [Install tools](install-tools.md) | [Поиск и пути](tools.ru.md) · [Установка утилит](install-tools.ru.md) |
| Optional connections | [`setup --connections`](connections.md) · [Access requirements](support.md#provider-requirements) | [Настройка подключений](connections.ru.md) · [Параметры целей](manual.ru.md#параметры-целей-и-снимки) |
| Upgrades and errors | [Migration and rollback](migration.md) · [Troubleshooting](troubleshooting.md) | [Восстановление](how-to.ru.md#восстановление) · [Решение проблем](how-to.ru.md#решение-проблем) |

### Investigations

Use a [direct report](manual.md#direct-reports) when you already know the input. It reads immediately. Use `plan`, `team` or `incident` for a preview; add `--run` and confirm with `yes` to collect. In chat, `offline` disables model calls. For a fully local replay, also select saved inputs.

| Topic | English | Русский |
|---|---|---|
| Guided tasks and `/do` | [Chat walkthroughs](workflows.md) · [Slash commands](manual.md#chat) | [Сценарии чата](workflows.ru.md) · [Команды чата](manual.ru.md#chat) |
| Local models, OpenAI and `/agent` | [Model setup and data sharing](chat.md) · [Multi-step checks](chat.md#multi-step-investigations) | [Чат и модели](how-to.ru.md#чат-и-модели) · [Режим агента](manual.ru.md#режим-агента) |
| Save, resume and compare | [Sessions and expiry](sessions.md) | [Пример повторного запуска](how-to.ru.md#как-продолжить-расследование) · [Сеансы](manual.ru.md#sessions) |
| Plan a read-only investigation | [Planning](planning.md) · [Check catalog](manual.md#check-catalog) | [План](manual.ru.md#plan) · [Каталог проверок](manual.ru.md#каталог-проверок) |
| Parallel checks, roles and budgets | [Specialist teams](team.md) | [Команда специалистов](how-to.ru.md#команда-специалистов-и-mcp) · [Параметры `team`](manual.ru.md#team) |
| Model Context Protocol | [Connect an MCP client](mcp.md) · [Server flags and limits](manual.md#mcp) | [Подключение клиента MCP](mcp.ru.md) · [Параметры сервера](manual.ru.md#mcp) |

### Systems

| Topic | English | Русский |
|---|---|---|
| Logs and containers | [`diagnose`](manual.md#diagnose) · [Docker](how-to.md#docker) | [Анализ логов](manual.ru.md#diagnose) · [Docker](how-to.ru.md#docker) |
| Kubernetes and Helm | [Live checks](how-to.md#kubernetes-and-helm) · [Snapshot files](manual.md#kubernetes-and-helm) | [Проверки в кластере](how-to.ru.md#kubernetes-и-helm) · [Файлы снимков](manual.ru.md#kubernetes-и-helm) |
| Prometheus, Loki and Grafana | [Rollout correlation](observability.md) | [Пример](how-to.ru.md#prometheus-loki-и-grafana) · [Запросы и лимиты](manual.ru.md#телеметрия) |
| Terraform, OpenTofu and Ansible | [Plan comparison and check-mode reports](infrastructure.md) | [Планы и отчёты Ansible](how-to.ru.md#terraform-opentofu-и-ansible) |
| Argo CD and Flux | [GitOps checks and permissions](infrastructure.md#inspect-a-gitops-resource) | [Примеры GitOps](how-to.ru.md#argo-cd-и-flux) · [Критерии готовности](manual.ru.md#gitops) |
| Cloud VMs | [AWS, Google Cloud, Azure, Yandex Cloud, Selectel and VK Cloud](cloud.md) | [Инвентаризация ВМ](how-to.ru.md#облачные-вм) · [Доступ и форматы](manual.ru.md#облачные-вм) |
| Linux over SSH | [Service state, disk and resource pressure](ssh.md) | [Подключение по SSH](how-to.ru.md#linux-по-ssh) · [Команды и пороги](manual.ru.md#linux-и-ssh) |

### Changes and CI

Diagnosing a problem and approving a write are separate decisions. For Deployment scaling and GitHub publication, review the target and use the fresh `approve ID` shown by the CLI. [Confirmation and access](manual.md#confirmation-and-access)

| Topic | English | Русский |
|---|---|---|
| Deployment capacity | [Replay an incident and compare results](incidents.md) | [Инциденты и масштабирование](how-to.ru.md#инциденты-и-масштабирование) · [`incident`](manual.ru.md#incident) |
| Scale a Deployment | [Permissions, engines and verification](changes.md) | [Диалог в чате](workflows.ru.md#изменить-число-реплик) · [`change scale`](manual.ru.md#change-scale) |
| Pin a Dockerfile image | [Test a patch or publish a draft PR](fixes.md) | [Пример](how-to.ru.md#docker) · [`fix` и публикация](manual.ru.md#fix) |
| Interrupted operation | [Scale recovery](changes.md#3-verify-or-recover) · [Partial publication](fixes.md#interrupted-or-failed-attempts) | [Аудит и восстановление](manual.ru.md#аудит-и-восстановление) |
| Git and GitHub Actions | [PR annotations, jobs and release checklists](automation.md) | [Git, PR и CI](how-to.ru.md#git-pr-и-ci) · [Чек-лист](manual.ru.md#checklist) |

## Reference

| Look up | English | Русский |
|---|---|---|
| Coverage and examples | [Feature inventory](features.md) · [Practical guide](how-to.md) | [Возможности](features.ru.md) · [Практическое руководство](how-to.ru.md) |
| Commands, flags and limits | [CLI reference](manual.md) · [Files and environment](manual.md#files-and-environment) | [Справочник CLI](manual.ru.md) · [Файлы и окружение](manual.ru.md#файлы-и-переменные-окружения) |
| Automation contract | [v2 compatibility](compatibility.md) · [Reports and exit codes](manual.md#reports-and-exit-codes) · [JSON schema](schema/report-v1.json) | [Отчёты и коды возврата](manual.ru.md#отчёты-и-коды-возврата) |
| Findings and evidence | [Rule catalog and evaluations](evaluations.md) · [Test cases](../evaluations/cases.json) · [First-check triage pilot](../evaluations/triage/README.md) | [Каталог правил](features.ru.md#каталог-правил-27-id) |

## Project

- **Releases:** [Changelog and test results](../CHANGELOG.md) · [Roadmap](../ROADMAP.md) · [Release workflow](../.github/workflows/release.yml)
- **Get help:** [Report a bug](../.github/ISSUE_TEMPLATE/bug.md) · [Propose an integration](../.github/ISSUE_TEMPLATE/integration.md) · [Report a vulnerability privately](../SECURITY.md)
- **Contribute:** [Contribution guide](../CONTRIBUTING.md) · [Repository instructions](../AGENTS.md) · [Pull request template](../.github/PULL_REQUEST_TEMPLATE.md) · [CI workflow](../.github/workflows/ci.yml)
- **Community:** [Governance](../GOVERNANCE.md) · [Code of conduct](../CODE_OF_CONDUCT.md) · [Apache 2.0 license](../LICENSE)

[Back to the task paths](#start-by-task) · [OpenDevOps in English](../README.md) · [OpenDevOps на русском](../README.ru.md)

[Yandex, Selectel, GitFlic and GitVerse](regional.md)

[Browser CLI (WebAssembly)](../web/README.md)

[Architecture and private installation evidence](agent-3.md)

[Archived 2.9 engineering checklist](agent-plan.md)

- [Open Loop brand assets](../assets/brand/README.md)
