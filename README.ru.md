# OpenDevOps 3.1.0

<picture>
  <img src="assets/brand/github/readme-banner.png" alt="OpenDevOps. Plan. Diagnose. Verify." width="100%">
</picture>

[English](README.md) · [Русский](README.ru.md) · [CLI](docs/manual.ru.md) · [GitHub Release v3.1.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.1.0)

[![CI](https://github.com/sugarisbad/OpenDevOps/actions/workflows/ci.yml/badge.svg)](https://github.com/sugarisbad/OpenDevOps/actions/workflows/ci.yml)

OpenDevOps помогает найти причину сбоя по журналам и снимкам. Начните с браузера или локальной программы. Отдельная установка нужна командам, которым важны проектные роли, история расследований и независимые согласования.

| Где работать | Первый шаг | Границы |
|---|---|---|
| [Браузер](https://app.opsmith.ru/cli/) | Выполните `demo ci` или загрузите очищенный файл | WASM работает во вкладке. Сценарий инцидента демонстрационный. |
| [Нативный CLI](docs/manual.ru.md) | Выполните `opendevops version`, затем `opendevops diagnose --file examples/rollout.log --json` из репозитория | Доступны локальные файлы и выбранные инструменты. Проверяйте цель перед разрешением изменений. |
| [Частная установка Linux Compose](docs/manual.ru.md#закрытая-установка-linux-compose) | Установите архив self-hosted и Linux-бинарник, проверьте готовность | Предварительная версия. Для каждого окружения отдельный адрес HTTPS, PostgreSQL и один брокер. Изменения только в лаборатории. |

[Руководство оператора](docs/operations.ru.md) · [Матрица функций](docs/features.ru.md) · [Дорожная карта](ROADMAP.md) · [Миграция](docs/migration.md)

К выпуску приложены SHA-256 и перечень Go-модулей в формате CycloneDX. Подписи издателя нет. Работа с внешними облачными аккаунтами, корпоративным SSO и реальной почтой не подтверждена.

## Быстрая проверка без подключения к облаку

Из корня репозитория выполните команды ниже. Первая выгрузка показывает сбой релиза в Yandex Cloud, вторая — состояние тестового кластера Selectel. Это примеры сохранённых данных. Команда GitVerse создаёт YAML для ручной проверки.

```sh
opendevops diagnose --file examples/rollout.log --json
opendevops ru capabilities
opendevops ru inspect --snapshot examples/cloud/ru-release.json
opendevops ru inspect --snapshot examples/cloud/ru-selectel.json
opendevops ru gitverse
```

## Установка

Скачайте [файл для своей системы и контрольные суммы v3.1.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.1.0). В [инструкции по установке](docs/how-to.ru.md#установка) есть команды для проверки SHA-256. Для готовых программ Go не нужен.

| Платформа | Скачать |
|---|---|
| Windows | [x64](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops-windows-amd64.exe) |
| macOS | [Apple silicon](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops-darwin-arm64) · [Intel](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops-darwin-amd64) |
| Debian / Ubuntu | [amd64.deb](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops_3.1.0_amd64.deb) · [arm64.deb](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops_3.1.0_arm64.deb) |
| Linux без установки пакета | [x86-64](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops-linux-amd64) · [ARM64](https://github.com/sugarisbad/OpenDevOps/releases/download/v3.1.0/opendevops-linux-arm64) |

Если у вас есть **Go 1.26 или новее** и каталог исполняемых файлов Go добавлен в `PATH`, вместо скачивания выполните:

```sh
go install github.com/sugarisbad/OpenDevOps/v3/cmd/opendevops@v3.1.0
```

Проверьте версию командой `opendevops version`. См. также: [сборка из исходников и запуск в Docker](docs/how-to.ru.md#как-получить-примеры) · [обновление и откат (EN)](docs/migration.md).

## Создать кластер с нуля

**Только нативный CLI.** Создание ресурсов может потребовать оплаты. До выполнения проверьте план и условия провайдера.

Запустите `opendevops chat --provider offline`. Выберите облако и тип кластера: управляемый Kubernetes или K3s на виртуальных машинах. До подтверждения вы увидите правила доступа и оценку расходов.

| Облако | Что написать в чате | Что произойдёт после подтверждения |
|---|---|---|
| [Yandex Cloud](docs/provision.ru.md) | `Разверни кластер в Яндекс Облаке` | OpenDevOps создаст платные ресурсы и проверит готовность кластера. Сохраните локальный журнал для восстановления и удаления. |
| [AWS, Google Cloud, Azure, Selectel или VK Cloud](docs/infra.ru.md) | `Разверни инфраструктуру в облаке` | OpenDevOps сохранит проект Terraform в новом локальном каталоге. Проверьте и примените план отдельно. Для K3s затем запустите приложенный сценарий Ansible. |

После развёртывания через Terraform напишите `Проверь готовность кластера`. OpenDevOps проверит версию API, готовность узлов и конечные точки DNS. [Пример диалога](docs/workflows.ru.md#начать-с-пустого-облачного-проекта).

Попробуйте предварительный просмотр на условных данных. Учётные данные не нужны:

```sh
opendevops provision --mode managed --profile lab --folder b1g0123456789abcdef0 --name demo --zone ru-central1-a --workers 2 --admin-cidr 203.0.113.8/32 --version 1.34
```

Кластер уже есть? Напишите `Разверни приложение`. В [руководстве](docs/platform.ru.md) разобраны выбор образа по хешу, база данных, Ingress и восстановление из снимка. Чтобы проверить манифесты, укажите параметры приложения и добавьте `--json` к команде `opendevops platform`.

Чтобы подготовить репозиторий к выпуску, напишите `Настрой CI/CD`. Проверьте Dockerfile, пайплайн и файлы GitOps перед сохранением в новый каталог. Если управляете Deployment напрямую, напишите `Обнови образ приложения`. [Как выпустить новую версию и вернуть предыдущую при сбое](docs/delivery.ru.md).

Напишите `Настрой мониторинг`, чтобы развернуть тестовый стек с дашбордом Grafana. Запрос `Спланируй обслуживание кластера` поможет проверить ресурсы узлов, оценить расходы и выявить ограничения для обновления. [Инструкция по мониторингу и эксплуатации](docs/observe.ru.md).

## Попробовать без подключения к кластеру

Распакуйте [архив с исходниками v3.1.0](https://github.com/sugarisbad/OpenDevOps/archive/refs/tags/v3.1.0.zip) или откройте свою копию репозитория. В каталоге, где лежит папка [examples/](examples/), выполните:

```sh
opendevops plan --snapshots examples/rollout --namespace staging --run "Почему упал деплой?"
```

Проверьте пути к трём файлам: в них сохранены данные о подах, событиях и релизах Helm. Введите `yes`, чтобы прочитать файлы. Если нужен только план, уберите `--run`. Для примера не нужны кластер, `kubectl`, Helm и учётные данные. Найдите в отчёте эти строки:

```text
Pod checkout-76bc6
  api waiting: CrashLoopBackOff
  api previous exit: OOMKilled (137)
  Warnings: BackOff
  Helm: checkout revision 12 (failed)
```

**Следующий шаг:** сравните пиковое потребление памяти с лимитом контейнера `api`. `OOMKilled` объясняет, почему процесс завершился в прошлый раз. По одному отчёту нельзя сказать, виновата ли в этом ревизия 12. [Добавить к проверке метрики и логи](docs/how-to.ru.md#prometheus-loki-и-grafana).

## Настройка для своей инфраструктуры

Запустите `opendevops` в терминале. Нажимайте **Enter**, чтобы пропустить необязательные вопросы [мастера настройки](docs/manual.ru.md#setup). В чате введите `/do`, чтобы увидеть список сценариев, или попробуйте запрос `Проверь CI`. Для выхода введите `/exit`.

- **Локальные утилиты.** Команда `opendevops setup --tools` [покажет найденные программы и пути](docs/tools.ru.md). С помощью [`opendevops setup --install`](docs/install-tools.ru.md) можно выбрать недостающие утилиты и проверить команды установки перед запуском.
- **Подключения.** При желании [сохраните параметры подключения](docs/connections.ru.md) командой `opendevops setup --connections`. Например, указав контекст Kubernetes и пространство имён, посмотрите план: `opendevops plan --saved "Проверь выкатку"`. Для выполнения проверок нужны `kubectl`, Helm и права на чтение.
- **Помощь модели.** Можно [подключить локальную модель или OpenAI](docs/how-to.ru.md#чат-и-модели). Модель может получить ваше сообщение и сводку результатов. OpenDevOps не включает исходные данные в сводку и не выполняет команды, сгенерированные моделью. Режим `offline` отключает модель, но проверки работающих систем могут обращаться к сети.
- **MCP.** [Подключите клиент Model Context Protocol](docs/mcp.ru.md) к выбранным проверкам локальных снимков. Клиент получает число срабатываний по правилам без доступа к работающей инфраструктуре.

## Я хочу…

| Задача | С чего начать |
|---|---|
| Разобраться в сбое развёртывания | [План проверок](docs/manual.ru.md#plan) · [Kubernetes и Helm](docs/how-to.ru.md#kubernetes-и-helm) · [Prometheus, Loki и Grafana](docs/how-to.ru.md#prometheus-loki-и-grafana) |
| Провести расследование в чате | [Примеры диалогов](docs/workflows.ru.md) · [Параллельные проверки](docs/manual.ru.md#team) · [Сохранить и продолжить](docs/how-to.ru.md#как-продолжить-расследование) |
| Проверить PR или найти сбойный шаг CI | [Git и GitHub Actions](docs/how-to.ru.md#git-pr-и-ci) · [Чек-лист релиза](docs/manual.ru.md#checklist) · [JSON и коды возврата](docs/manual.ru.md#отчёты-и-коды-возврата) |
| Проверить контейнеры, серверы или ВМ | [Docker](docs/how-to.ru.md#docker) · [Linux по SSH](docs/how-to.ru.md#linux-по-ssh) · [Облачные ВМ](docs/how-to.ru.md#облачные-вм) |
| Сравнить изменения инфраструктуры | [Terraform, OpenTofu и Ansible](docs/how-to.ru.md#terraform-opentofu-и-ansible) · [Argo CD и Flux](docs/how-to.ru.md#argo-cd-и-flux) |
| Подготовить изменение | [Разбор инцидента](docs/how-to.ru.md#инциденты-и-масштабирование) · [Масштабирование Deployment](docs/manual.ru.md#change-scale) · [Черновик PR с фиксацией образа в Dockerfile](docs/manual.ru.md#fix) |
| Найти параметр или устранить ошибку | [Справочник CLI](docs/manual.ru.md) · [Решение проблем](docs/how-to.ru.md#решение-проблем) · [Все возможности](docs/features.ru.md) |

Диагностика только читает данные. Ответ `yes` в плане разрешает их сбор. Для изменения числа реплик Deployment или публикации черновика PR на GitHub нужно [отдельно подтвердить конкретное изменение командой `approve ID`](docs/manual.ru.md#подтверждение-и-права-доступа).

[Вся база знаний](docs/README.ru.md) · [История версий](CHANGELOG.md) · [Планы](ROADMAP.md) · [Участие в проекте](CONTRIBUTING.md) · [Безопасность](SECURITY.md) · [Apache 2.0](LICENSE)

## Проверка развёртывания в CLI

В установленной версии выполните `opendevops ru release init --help`. В [инструкции первого запуска](docs/regional.md) описаны шаблоны и профили Prometheus. Команда не развёртывает сервисы.
