# Установка недостающих клиентов

**Руководство для нативной версии 3.1.0.** Сверьтесь с [матрицей режимов](features.ru.md). В [частной панели](operations.ru.md) доступна ограниченная часть команд.


[База знаний](README.ru.md) · [Далее: подключения](connections.ru.md)

[English](install-tools.md) · Русский · [Поиск программ, пути и требования](tools.ru.md)

Начиная с версии 2.3.0 OpenDevOps предлагает установить нужные клиенты **после сохранения путей к программам** в терминальном мастере. Чтобы повторить только этот шаг, выполните:

```sh
opendevops setup --install
```

1. Номера получают только программы со статусом `missing`. Если таких нет, вопрос не появится. Явно заданный путь со статусом `unavailable` сохраняет приоритет: исправьте его или выполните `opendevops setup --tool NAME --reset` и повторите попытку. Команда `opendevops setup --tools` только проверяет файлы.
2. На вопрос `Install missing tools (names or numbers, comma-separated; Enter to skip):` ответьте, например, `git, kubectl` или `1, 3`. Используйте номера **из текущего списка**. Enter или `skip` пропускает установку. Если хотя бы один пункт неверен, нужно повторить весь ввод. Повторяющиеся пункты выполняются один раз, в порядке первого упоминания.
3. Проверьте каждую команду, включая путь к программе и идентификатор пакета. Для клиентов, требующих ручной установки, появятся инструкции. Чтобы запустить показанные команды, введите **`yes`**. Любой другой ответ пропускает установку. До подтверждения OpenDevOps не запускает менеджер пакетов, не начинает загрузку и не запрашивает повышение прав.
4. Отвечайте на вопросы менеджера пакетов в терминале или окне установщика. Возможны установка зависимостей, обновление метаданных, изменение системных файлов и запрос прав администратора. У некоторых пакетов дополнительных вопросов нет. OpenDevOps не запускает командную оболочку, не принимает соглашения за вас, не добавляет репозитории и не устанавливает менеджер пакетов.

## Таблица пакетов

Ссылки в первом столбце ведут к инструкциям по ручной установке. **—** означает установку вручную. Имя пакета указывает, что будет запрошено у имеющегося менеджера, но не гарантирует доступность или совместимую версию. До подтверждения проверьте настроенные источники пакетов и правила своей организации.

| Программа | Windows x64 · WinGet | macOS · Homebrew | Linux · APT | Linux · DNF |
|---|---|---|---|---|
| [git](https://git-scm.com/downloads) | `Git.Git` | `git` | `git` | `git` |
| [docker](https://docs.docker.com/get-started/get-docker/) | `Docker.DockerCLI` | `docker` | `docker-cli` | `docker-cli` |
| [kubectl](https://kubernetes.io/docs/tasks/tools/) | `Kubernetes.kubectl` | `kubernetes-cli` | `kubectl` | `kubectl` |
| [helm](https://helm.sh/docs/intro/install/) | `Helm.Helm` | `helm` | — | `helm` |
| [ssh](https://www.openssh.com/portable.html) | — | `openssh` | `openssh-client` | `openssh-clients` |
| [terraform](https://developer.hashicorp.com/terraform/install) | `Hashicorp.Terraform` | — | `terraform` | `terraform` |
| [ansible-playbook](https://docs.ansible.com/projects/ansible/latest/installation_guide/intro_installation.html) | — | `ansible` | `ansible-core` | `ansible-core` |
| [aws](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html) | `Amazon.AWSCLI` | `awscli` | `awscli` | `awscli2` |
| [gcloud](https://cloud.google.com/sdk/docs/install) | `Google.CloudSDK` | `gcloud-cli` (cask) | `google-cloud-cli` | `google-cloud-cli` |
| [az](https://learn.microsoft.com/cli/azure/install-azure-cli) | `Microsoft.AzureCLI` | `azure-cli` (cask) | `azure-cli` | `azure-cli` |
| [yc](https://yandex.cloud/ru/docs/cli/quickstart) | — | — | — | — |
| [openstack](https://docs.openstack.org/python-openstackclient/latest/) | — | `openstackclient` | `python3-openstackclient` | `python3-openstackclient` |

### Менеджеры пакетов и ограничения

- **Windows x64:** `%LOCALAPPDATA%\Microsoft\WindowsApps\winget.exe install --id ID --exact --source winget --interactive --no-upgrade`. Если программа не найдена, проверьте [установщик приложений](https://learn.microsoft.com/windows/package-manager/winget/) и его псевдоним запуска. В [каталоге WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests) есть манифесты от сообщества. Для SSH включите **Клиент OpenSSH** в дополнительных компонентах Windows. Для Ansible используйте Linux-версию OpenDevOps внутри WSL.
- **macOS:** `/opt/homebrew/bin/brew` на Apple silicon, `/usr/local/bin/brew` на Intel. Команда — `brew install --formula NAME` или `brew install --cask NAME` согласно пометке в таблице. См. [каталог Homebrew](https://formulae.brew.sh/). Для Terraform нужен отдельный репозиторий Homebrew от HashiCorp или готовый двоичный файл; следуйте инструкции поставщика. Для `yc` используйте инструкцию Yandex Cloud: cask в Homebrew загружает сценарий без фиксированной контрольной суммы.
- **Linux:** `/usr/bin/apt-get install --no-remove --no-upgrade --no-install-recommends NAME` имеет приоритет перед `/usr/bin/dnf install NAME`. Пользователям без прав root нужен `/usr/bin/sudo`, он будет показан в команде. Если его нет, попросите администратора установить клиент. Сверьтесь с каталогом своей версии [Debian](https://packages.debian.org/stable/), [Ubuntu](https://packages.ubuntu.com/) или [Fedora](https://packages.fedoraproject.org/). Пакет `docker-cli` доступен в [Debian 13](https://packages.debian.org/trixie/docker-cli) и [новых версиях Fedora](https://packages.fedoraproject.org/pkgs/moby-engine/docker-cli/); в репозитории Docker он называется `docker-ce-cli`. Могут понадобиться репозитории Kubernetes, HashiCorp, Google или Microsoft. OpenDevOps пропускает `helm` в APT, чтобы не установить одноимённую программу другого назначения; [пакет `helm` в Fedora](https://packages.fedoraproject.org/pkgs/helm/helm/) предназначен для Kubernetes.
- **Другая платформа, нестандартный путь к менеджеру или недоступный пакет:** воспользуйтесь ссылками выше либо одобренным в организации способом установки. OpenDevOps не переключается на другой источник или сценарий загрузки. Docker нужен доступ к движку, `kubectl` — к кластеру. Проверьте [требования к клиентам](tools.ru.md), особенно AWS CLI v2, Terraform 1.x, ansible-core 2.20+ и OpenStackClient 10.1+. В дистрибутиве могут быть более старые версии.

## Проверка и восстановление

Мастер повторяет поиск программы перед запуском каждой команды и после её завершения, не запуская сам клиент. Ошибка команды, прерывание или превышение лимита в 15 минут на команду останавливает установку остальных программ. Уже установленные пакеты не удаляются; внешний установщик может ещё работать. Прежде чем повторить попытку, проверьте его состояние и сообщения.

Если менеджер сообщил об успехе, а статус всё ещё `missing`, откройте новый терминал, чтобы применились изменения `PATH`. Проверьте файл или задайте полный путь, включая имя файла:

```sh
opendevops setup --tools
opendevops setup --tool kubectl --path "/opt/team tools/kubectl"
```

Установка не сохраняет найденные пути и не проверяет версии, авторизацию или права доступа. Примеры для Windows и разбор ошибок см. в разделе [Поиск программ](tools.ru.md).
