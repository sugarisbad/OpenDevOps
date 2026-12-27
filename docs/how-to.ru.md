# OpenDevOps v3.1.0: практическое руководство

**Руководство для нативной версии 3.1.0.** Сверьтесь с [матрицей режимов](features.ru.md). В [частной панели](operations.ru.md) доступна ограниченная часть команд.


[English](how-to.md) · **Русский** · [База знаний](README.ru.md) · [Справочник команд](manual.ru.md) · [Возможности](features.ru.md) · [Инструменты](tools.ru.md) · [Сценарии чата](workflows.ru.md)

Начните с разбора неудачной выкатки по сохранённым данным. Для этого не нужны кластер, облачная учётная запись или модель. Затем выберите пример для своей инфраструктуры. Перед подключением замените `lab`, `staging`, `checkout` и другие условные значения на свои.

- [Установка](#установка) · [Настройка инструментов](#настройка-инструментов) · [Сохранение и выбор подключений](#сохранение-и-выбор-подключений) · [Как получить примеры](#как-получить-примеры)
- [Чат и модели](#чат-и-модели) · [Как продолжить расследование](#как-продолжить-расследование)
- [Git, PR и CI](#git-pr-и-ci) · [Docker](#docker) · [Kubernetes и Helm](#kubernetes-и-helm)
- [Prometheus, Loki и Grafana](#prometheus-loki-и-grafana) · [Terraform, OpenTofu и Ansible](#terraform-opentofu-и-ansible) · [Argo CD и Flux](#argo-cd-и-flux)
- [Облачные ВМ](#облачные-вм) · [Linux по SSH](#linux-по-ssh) · [Команда специалистов и MCP](#команда-специалистов-и-mcp)
- [Инциденты и масштабирование](#инциденты-и-масштабирование) · [Восстановление](#восстановление) · [Решение проблем](#решение-проблем)

## Установка

Выберите **один** способ. Для установки готовой программы скачайте файл для своей платформы и список контрольных сумм со [страницы выпуска v3.1.0](https://github.com/sugarisbad/OpenDevOps/releases/tag/v3.1.0). Выполните подходящий блок команд в каталоге загрузки. Для готовых исполняемых файлов и пакетов Go не нужен.

| Платформа | Исполняемый файл (`SHA256SUMS`) | Пакет Debian / Ubuntu (`SHA256SUMS-deb`) |
|---|---|---|
| Linux x86-64 | `opendevops-linux-amd64` | `opendevops_3.1.0_amd64.deb` |
| Linux ARM64 | `opendevops-linux-arm64` | `opendevops_3.1.0_arm64.deb` |
| macOS Intel | `opendevops-darwin-amd64` | — |
| macOS Apple silicon | `opendevops-darwin-arm64` | — |
| Windows x64 | `opendevops-windows-amd64.exe` | — |

**Debian / Ubuntu.** Программа установится в `/usr/bin/opendevops`. Если позже понадобится удалить пакет, выполните `sudo apt remove opendevops`.

```sh
file="opendevops_3.1.0_$(dpkg --print-architecture).deb"
awk -v f="$file" '$2 == f' SHA256SUMS-deb | sha256sum --check &&
  sudo apt install "./$file"
```

**Linux / macOS без пакета.** Запустите Bash или zsh в обычном терминале (на Apple silicon — без Rosetta). Команды проверяют выбранный файл и устанавливают его для текущего пользователя.

```sh
(
  set -e
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) exit 1 ;;
  esac
  case "$(uname -s)" in
    Linux) file="opendevops-linux-$arch"; sum=sha256sum ;;
    Darwin) file="opendevops-darwin-$arch"; sum=shasum ;;
    *) exit 1 ;;
  esac
  expected=$(awk -v f="$file" '$2 == f {print $1}' SHA256SUMS)
  if [ "$sum" = shasum ]; then
    actual=$(shasum -a 256 "$file" | awk '{print $1}')
  else
    actual=$(sha256sum "$file" | awk '{print $1}')
  fi
  [ -n "$expected" ] && [ "$actual" = "$expected" ] || { echo "SHA-256 mismatch"; exit 1; }
  mkdir -p "$HOME/.local/bin"
  install -m 755 "$file" "$HOME/.local/bin/opendevops"
)
export PATH="$HOME/.local/bin:$PATH"
```

Добавьте строку `export` в профиль оболочки, чтобы путь сохранился для новых терминалов.

**Windows x64 (PowerShell).** Перед заменой файла закройте запущенные экземпляры программы.

```powershell
& {
    $ErrorActionPreference = 'Stop'
    $file = 'opendevops-windows-amd64.exe'
    $hash = (Get-FileHash $file -Algorithm SHA256).Hash
    if ((Get-Content SHA256SUMS) -notcontains "$hash  $file") { throw 'SHA-256 mismatch' }
    $bin = "$env:LOCALAPPDATA\OpenDevOps\bin"
    New-Item -ItemType Directory -Force -Path $bin | Out-Null
    Copy-Item $file "$bin\opendevops.exe" -Force
    $env:Path = "$bin;$env:Path"
}
```

Для новых терминалов добавьте `%LOCALAPPDATA%\OpenDevOps\bin` в переменную `Path` своего пользователя.

**Go 1.26 и новее**: добавьте `GOBIN` (обычно `GOPATH/bin`) в `PATH` и выполните:

```sh
go install github.com/sugarisbad/OpenDevOps/v3/cmd/opendevops@v3.1.0
```

**Проверка после любой установки** в Bash, zsh или PowerShell:

```sh
opendevops version
echo 'Warning: ImagePullBackOff' | opendevops diagnose --file - --json
```

Ожидайте `opendevops 3.1.0` и `POD002` в `findings`. При обновлении сохраните предыдущий проверенный пакет или исполняемый файл до успешного завершения обеих проверок. Используйте тот же каталог установки, чтобы старая версия не оказалась первой в `PATH`.

## Настройка инструментов

Выполните `opendevops` или `opendevops chat` без аргументов в терминале. При первом запуске, в том числе после обновления со старой версии, обе команды открывают полный мастер. Для работы с готовыми примерами достаточно нажать **Enter в каждом списке**, затем ввести `/exit` в чате. `opendevops setup` повторно открывает мастер без запуска чата.

1. **Проверьте пути.** Поиск проверяет файлы без запуска. На вопрос `Tool name to configure` введите имя из списка, затем абсолютный путь без аргументов или `-` для сброса. Нажмите Enter в списке утилит для сохранения.
2. **Выберите недостающие клиенты.** Введите имена или номера через запятую, например `kubectl,helm`, если оба есть в списке. Проверьте команды пакетного менеджера и введите ровно `yes` для установки или нажмите Enter для пропуска. Менеджер может запросить права администратора. См. [поддерживаемые системы и ручную установку](install-tools.ru.md). Чтобы повторить только этот шаг, выполните `opendevops setup --install`.
3. **Выберите подключения** по инструкции ниже или нажмите Enter для завершения. Выйдите из чата через `/exit`. Проверьте результат поиска командой `opendevops setup --tools`, при необходимости в новом терминале.

Если найдена другая копия программы, выполните `opendevops setup --tool NAME --path ABSOLUTE_PATH`. Укажите имя из списка и полный путь к доверенному исполняемому файлу вместе с именем файла. Например, выберите **один** вариант:

```sh
opendevops setup --tool kubectl --path /usr/local/bin/kubectl
```

```powershell
opendevops setup --tool kubectl --path "C:\Tools\kubectl.exe"
```

Снова выполните `opendevops setup --tools`. Ожидайте `override` и свой путь. Статус `unavailable` означает, что заданный в `tools.json` путь недоступен. Утилиту нельзя использовать, пока вы не исправите или не сбросите путь. Команда `opendevops setup --tool NAME --reset`, например `opendevops setup --tool kubectl --reset`, возвращает поиск сначала по абсолютным путям в `PATH`, затем в стандартных каталогах (`standard`). При `missing` исполняемый файл найти не удалось. Для доступа к ресурсам нужны учётные данные и права.

## Сохранение и выбор подключений

Откройте [мастер подключений](connections.ru.md) командой `opendevops setup --connections`. Например, чтобы проверить кластер и его метрики:

1. Введите `kubernetes,prometheus`. Укажите при необходимости абсолютный путь к одному существующему файлу kubeconfig, затем контекст и пространство имён. Файл применяется ко всем вызовам `kubectl` и Helm, если не задана переменная `KUBECONFIG`. Подтвердите проверку `kubectl auth can-i get pods` ответом `y` или пропустите её клавишей Enter. Для получения списков подов и событий нужны отдельные права `list`.
2. Укажите адрес Prometheus, например `https://metrics.example.org`. Токен вводите только в скрытом поле. Enter оставляет текущее значение или пропускает необязательное поле, `-` очищает необязательное открытое поле. Необязательная проверка `[y/N]` запрашивает данные за последнюю минуту с лимитом `1` в сохранённом пространстве имён или `default`. Каждое подключение сохраняется отдельно до проверки доступа. Если войти не удалось, выберите подключение ещё раз.
3. Введите `status` для просмотра настроек, затем нажмите Enter в меню для завершения. `opendevops setup --status` также показывает источники учётных данных. Отметка о сохранении в системном хранилище не гарантирует, что ключ или токен действует. `opendevops setup --forget prometheus` удаляет подключение и сохранённый токен. Переменные окружения и сеансы внешних CLI остаются в силе.

Цели подключаются автоматически только при интерактивном запуске `opendevops` или `opendevops chat` без аргументов. При наличии флагов или запроса добавьте `--saved`. Попробуйте команды по отдельности, подставив свои Deployment и числа реплик:

```sh
opendevops plan --saved "Проверь Kubernetes и Prometheus"
opendevops team --saved --allow pods,events,prometheus "Проверь Kubernetes и Prometheus"
opendevops incident --saved --deployment checkout --from 2 --to 3 --allow pods,events "Проверь Kubernetes"
opendevops chat --saved --provider offline "Проверь Kubernetes"
```

Первые три команды показывают план. Для сбора добавьте `--run` перед запросом и подтвердите словом `yes`. Чат сам запросит подтверждение. `incident` подключает только кластер и телеметрию. Явные параметры имеют приоритет: для облака укажите оба значения, при смене хоста — все параметры SSH, при смене контекста кластера — пространство имён. `--saved` несовместим с `--snapshots`, `--cloud-snapshots` и `--linux-snapshots`. Другой флаг, `--save`, записывает историю чата.

## Как получить примеры

Распакуйте [ZIP с исходным кодом v3.1.0](https://github.com/sugarisbad/OpenDevOps/archive/refs/tags/v3.1.0.zip) и откройте каталог, в котором находится `examples/`, или воспользуйтесь Git:

```sh
git clone --branch v3.1.0 --depth 1 https://github.com/sugarisbad/OpenDevOps.git
cd OpenDevOps
opendevops diagnose --file examples/rollout.log
opendevops plan --snapshots examples/rollout --namespace staging "Проверь выкатку"
opendevops plan --snapshots examples/rollout --namespace staging --run "Проверь выкатку"
```

В **журнале** ошибка `POD002` в строке 2 предшествует `HELM001` в строке 4. Сначала проверьте тег образа, реестр и права на скачивание. **Каталог снимков** содержит отдельный пример. Предварительный план перечислит `pods`, `events` и `releases`. При выполнении последней команды проверьте пути, введите `yes` и нажмите Enter. В отчёте найдите:

```text
Pod checkout-76bc6
  api waiting: CrashLoopBackOff
  api previous exit: OOMKilled (137)
  Warnings: BackOff
  Helm: checkout revision 12 (failed)
```

Сравните пиковое потребление памяти с лимитом контейнера, прежде чем считать причиной сбоя ревизию Helm.

**Как выбрать режим работы:**

| Задача | Как выполнить |
|---|---|
| Сразу получить отчёт | `review`, `diagnose`, `ci`, `terraform`, `opentofu`, `ansible` и `gitops` принимают `--file FILE` или `--file -` для чтения из stdin. Прямые команды для работающих систем тоже сразу читают данные. |
| Сначала проверить план | `plan`, `team` и `incident` показывают план без обращения к ресурсам. Указывайте все параметры **перед одним запросом в кавычках**. Добавьте `--run` и введите `yes` для сбора данных. Другой ответ отменяет запуск. Указывайте имена файлов: stdin нужен для подтверждения. |
| Задать вопрос в терминале | `opendevops chat` или разовый запрос `opendevops "Проверь Docker"`. Пути, имена и параметры подключения задавайте флагами или в ответах на локальные вопросы. Без модели программа ищет ключевые слова на русском и английском языках и может не учесть отрицание. |
| Автоматизировать проверку | Используйте прямую команду с `--json` и при необходимости `--fail-on-finding`. Разделяйте stderr и stdout. См. [схему отчёта](schema/report-v1.json). |

Чтобы проверить сохранённые данные в контейнере, выполните в каталоге исходного кода (Bash):

```sh
docker build -t opendevops:local .
docker run --rm -i opendevops:local diagnose --file - < examples/rollout.log
```

Минимальный образ содержит CLI и корневые сертификаты. Для работы с внешними утилитами установите программу на хост. Чтобы собрать её из исходного кода с помощью Go, выполните `go build -o bin/ ./cmd/opendevops` и запускайте `./bin/opendevops` или `.\bin\opendevops.exe`.

## Чат и модели

**Без модели** начните с команды:

```sh
opendevops chat --provider offline --snapshots examples/rollout --namespace staging
```

После приглашения `>` введите `Почему упала выкатка?`, затем `yes`. Посмотрите `/history`. Введите `/do ci`, укажите `examples/ci/failed.json` и подтвердите чтение через `yes`. Два задания завершились ошибкой или по тайм-ауту, одно отменено. `/do` показывает список диалогов, `/help` — команды, `/exit` закрывает чат. Пошаговые диалоги запрашивают поля отдельно и не записывают разрешения в историю расследований.

Режим `offline` отключает обращения к модели. **Проверки работающих систем всё равно могут обращаться к сети.** Для полностью автономного разбора используйте сохранённые данные. В чате со снимками недоступны `/do fix` и `/do scale`. Для этих задач откройте новый чат без параметров снимков.

**С локальной моделью** запустите Ollama и скачайте модель, обученную следовать инструкциям, или выберите уже установленную:

```sh
ollama pull qwen2.5:7b
opendevops models --url http://127.0.0.1:11434/v1
opendevops setup --provider local --url http://127.0.0.1:11434/v1 --model qwen2.5:7b
opendevops check-api
opendevops diagnose --file examples/rollout.log --ask "Какой симптом проверить первым?"
```

Скопируйте точный идентификатор из `models`. Для LM Studio используйте `http://127.0.0.1:1234/v1`, для llama.cpp — `http://127.0.0.1:8080/v1`, для vLLM — `http://127.0.0.1:8000/v1` в **обеих** командах. Предварительно загрузите модель и запустите сервер с совместимым с OpenAI API. Укажите локальный HTTP-адрес петлевого интерфейса, порт и `/v1`. При локальной ошибке программа не переключается на OpenAI.

**Для OpenAI** запустите `opendevops setup --connections`, выберите `openai`, при желании укажите ID модели и решите, использовать ли OpenAI по умолчанию для чата и советов. Затем введите ключ в поле со скрытым вводом. Ключ сохранится в Диспетчере учётных данных Windows, Связке ключей macOS или Secret Service в Linux. На сервере без интерактивного сеанса передайте `OPENAI_API_KEY` через хранилище секретов. Переменная имеет приоритет и действует даже после `opendevops setup --remove-key`.

В следующем примере OpenAI становится провайдером по умолчанию. Пропустите первую команду, если уже выбрали `y` в мастере.

```sh
opendevops setup --provider openai
opendevops check-api
opendevops chat --snapshots examples/rollout --namespace staging
```

`check-api` проверяет доступ к метаданным модели. Возможность генерации, баланс и поддержку вызова инструментов проверяйте отдельно. Само наличие ключа не включает облачный чат. Порядок приоритета: `chat --provider`, затем `OPENDEVOPS_PROVIDER`, затем сохранённые настройки. Для OpenAI используйте `OPENDEVOPS_MODEL`, для локальной модели — `OPENDEVOPS_LOCAL_MODEL` и `OPENDEVOPS_LOCAL_URL`. Чтобы по умолчанию отключить обращения к моделям, выполните `opendevops setup --provider offline`.

**Задайте уточняющий вопрос** в чате с моделью. Введите `Проверь выкатку`, подтвердите сбор, затем спросите `/ask Как отличить слишком низкий лимит памяти от утечки?`. Если модель поддерживает вызов инструментов, попробуйте `/agent Начни с Helm, при необходимости проверь поды и события` или:

```sh
opendevops chat --agent --snapshots examples/rollout --namespace staging "Начни с Helm. Если релиз завершился ошибкой, проверь поды и события."
```

Модель может сразу ответить, предложить локальный диалог или запросить проверки. Каждую группу проверок подтверждают отдельным `yes` (до трёх групп, четырёх обращений к модели и пяти минут). Смотрите, какие шаги отмечены `[ok]`. Модель не задаёт аргументы команд и не даёт разрешения на запись.

**Какие данные передаются:** для выбора действия программа может отправить модели ваше сообщение дословно ещё до показа плана. Для рекомендаций передаются вопрос и число срабатываний по правилам с названиями; в режиме агента также передаются имена проверок. OpenDevOps исключает исходные данные и идентификаторы ресурсов из автоматически подготовленной сводки. Не включайте секреты и идентификаторы в сообщения. Ответ модели отображается как текст.

## Как продолжить расследование

```sh
opendevops chat --provider offline --save --ttl 24h --snapshots examples/rollout --namespace staging "Проверь выкатку"
opendevops sessions list
opendevops sessions show ID
opendevops chat --provider offline --resume ID --snapshots examples/rollout --namespace staging
```

Подтвердите первый сбор данных. Вместо `ID` подставьте выданный идентификатор из 16 символов. Введите `/history`, затем `/rerun` и подтвердите запуск. Для тех же данных ожидайте `POD003: 1 -> 1`. Сравнивается число срабатываний правил. Укажите цели заново и проверьте, что сравниваете одни и те же ресурсы.

Чат держит в памяти 20 завершённых расследований. `/save` сохраняет снимок, `/clear` очищает память. В файле сессии остаются типы проверок, время и счётчики, без переписки, исходных данных, целей и разрешений. По умолчанию срок хранения — семь дней. Удалите одну копию командой `opendevops sessions delete ID` или просроченные копии командой `opendevops sessions prune`.

## Git, PR и CI

**Проверьте патч** из каталога, содержащего `examples/`:

```sh
opendevops review --file examples/deployment.diff
opendevops review --file examples/deployment.diff --github
opendevops checklist --version v3.1.0 --file examples/deployment.diff
```

Ожидайте `K8S001` из-за нулевого числа реплик и `IMG001` из-за `:latest`. Вторая команда выводит предупреждения GitHub Actions. Третья создаёт чек-лист в Markdown с задачами по сработавшим правилам, тестами, шагами выпуска и подготовкой отката.

**В своём репозитории** загрузите историю базовой и проверяемой веток. Выберите подходящее сравнение:

```sh
opendevops review
opendevops review --staged
opendevops review --base origin/main
git diff HEAD -- deploy/ | opendevops review --file - --json
opendevops checklist --version v3.1.0 --base v3.0.0 > release.md
```

По умолчанию сравниваются отслеживаемые изменения с `HEAD`; `--staged` проверяет индекс; `--base` проверяет коммиты с общего предка веток. Правила применяются к добавленным строкам в Dockerfile, Containerfile и YAML. Для чек-листа укажите свои теги выпусков. Тесты и публикацию выполняйте отдельно.

**Сделайте проверку обязательной для PR.** Например, сохраните в своём проекте файл `.github/workflows/review.yml`:

```yaml
name: Deployment review
on: pull_request
permissions:
  contents: read
jobs:
  review:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v6
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: actions/setup-go@v6
        with:
          go-version: '1.26.x'
          cache: false
      - run: go install github.com/sugarisbad/OpenDevOps/v3/cmd/opendevops@v3.1.0
      - env:
          BASE_SHA: ${{ github.event.pull_request.base.sha }}
        run: opendevops review --base "$BASE_SHA" --github --fail-on-finding
```

Уберите `--fail-on-finding`, если достаточно предупреждений. При отсутствии срабатываний `--github` ничего не выводит. Для `--json` или `--ask` используйте отдельный запуск.

**Найдите упавшее задание.** Сначала проверьте сохранённые примеры. Для своего запуска авторизуйте `gh` с правом чтения Actions, откройте репозиторий и замените `RUN_ID` идентификатором из URL запуска (`/actions/runs/…`).

```sh
opendevops ci --file examples/ci/failed.json
opendevops ci --file examples/ci/healthy.json --fail-on-finding
gh run view RUN_ID --json jobs | opendevops ci --file - --json --fail-on-finding
```

В примере со сбоем четыре задания. Начните с `Run unit tests` и шага `Wait for readiness`, который превысил время ожидания. Браузерные тесты отменены. Передайте полный список заданий. Расхождение с `total_count` считается ошибкой входных данных.

**Коды завершения:** `0` — успешная работа, в том числе со срабатываниями без `--fail-on-finding`; `1` — правила сработали при включённом `--fail-on-finding`; `2` — ошибка, отмена или неполный сбор, даже если отчёт выведен. Сразу после команды проверьте `$?` в Bash/zsh или `$LASTEXITCODE` в PowerShell. Не смешивайте stderr с JSON через `2>&1`.

## Docker

**Воспроизведите** состояние контейнера, затем проверьте **работающие контейнеры** в текущем контексте Docker:

```sh
echo 'api Restarting (1) 3 seconds ago' | opendevops diagnose --file -
docker context show
opendevops diagnose --source docker
opendevops plan --run "Проверь Git и Docker"
```

`CTR001` означает перезапуск или завершение с ненулевым кодом, `CTR002` — сбой проверки работоспособности. Изучите журнал запуска и параметры проверки. Совместный план использует текущий репозиторий и демон Docker. Планы со снимками исключают обращения к Git и Docker. Для сохранённых патчей и текстовых статусов используйте `--file`.

Чтобы выбрать конкретное подключение к Docker Engine, возьмите имя из `docker context ls` и посмотрите план: `opendevops plan --docker-context lab "Проверь Docker"`. В `chat` и `team` доступен тот же флаг. Можно сохранить `docker` в мастере и использовать `--saved`. Мастер предлагает отдельно проверить доступ через `docker info`.

**Зафиксируйте образ в Dockerfile и откройте черновик PR.** В своём репозитории найдите строку `FROM …:latest` без переменных, уже зафиксированную в локальной ветке `main`. Присвойте `DIGEST` проверенное в реестре значение `sha256:` с 64 шестнадцатеричными цифрами в нижнем регистре. Уточните путь и номер строки, считая с единицы.

```sh
opendevops fix --repo . --base main --file Dockerfile --line 1 --digest "$DIGEST"
opendevops fix --repo . --base main --file Dockerfile --line 1 --digest "$DIGEST" --publish OWNER/REPO
```

Сначала выполните первую команду локально. `tested` означает, что патч применился к отдельной копии и устранил `IMG001`. Соберите и протестируйте образ отдельно. Для вывода только патча добавьте `--patch`. Потренироваться можно на [временном репозитории Git](fixes.md#try-it-locally).

Вторую команду выполняйте для публикации. Сверьте базовые коммиты на GitHub.com и локально. Сохраните токен для `github` через `setup --connections` или задайте `GH_TOKEN` (имеет приоритет). Необязательная проверка GitHub запрашивает только ID пользователя (`viewer`) через GraphQL. Права записи в содержимое репозитория и pull requests выдаются отдельно. Проверьте репозиторий, SHA, ветку и патч. В течение пяти минут введите `approve ` и точный новый ID. Ожидайте `draft_created`, новую ветку, коммит и черновик PR. Решение о слиянии принимается отдельно.

## Kubernetes и Helm

**По снимкам** повторите [пример с тремя шагами](#как-получить-примеры). **Для работающего кластера** перед прямыми проверками уточните текущий контекст. Если вы сохранили путь к kubeconfig в мастере, укажите тот же файл в переменной `KUBECONFIG` оболочки, чтобы отдельная команда `kubectl` проверяла ту же конфигурацию:

```sh
kubectl config current-context
opendevops diagnose --source kubernetes --namespace staging
opendevops diagnose --source helm --namespace staging
opendevops plan --context lab --namespace staging --run "Проверь выкатку"
```

Прямые команды читают состояния подов или неудачные и незавершённые релизы в текущем контексте. План явно использует `lab`, через `kubectl` получает поды и события-предупреждения, а через Helm — первую страницу развёрнутых, неудачных и незавершённых релизов. Для подов и событий без Helm укажите `Проверь Kubernetes`. Проверьте права чтения в пространстве имён для каждой утилиты.

**Сохраните собственные снимки** в закрытом каталоге (Bash). Последнюю команду выполняйте только после успешного экспорта всех трёх файлов:

```sh
snap=$(mktemp -d)
kubectl --context lab -n staging get pods -o json > "$snap/pods.json"
kubectl --context lab -n staging get events --field-selector=involvedObject.kind=Pod,type=Warning -o json > "$snap/events.json"
helm list --kube-context lab -n staging --deployed --failed --pending -o json > "$snap/releases.json"
opendevops plan --snapshots "$snap" --namespace staging --run "Проверь выкатку"
```

События сопоставляются с подом по UID и пространству имён. Для привязки к Helm используется метка `app.kubernetes.io/instance`. Если связь отсутствует, проверьте метки. Ограничьте доступ к файлам: в них может быть конфигурация приложений.

## Prometheus, Loki и Grafana

**Сравните снимки** сбоя и спокойного периода в одном 15-минутном окне:

```sh
opendevops plan --snapshots examples/rollout --namespace staging --until 2026-01-15T12:15:00Z --run "Проверь выкатку, Prometheus, Loki и Grafana"
opendevops plan --snapshots examples/quiet --namespace staging --until 2026-01-15T12:15:00Z --run "Проверь Prometheus, Loki и Grafana"
```

В первом отчёте для проблемного пода найдены один недоступный источник метрик, две строки журнала с признаками ошибок и одна аннотация (`OBS003`). Во втором источник снова доступен, подходящих записей журнала и аннотаций нет. Сохраняйте исходные ответы API как `prometheus.json`, `loki.json`, `grafana.json`. Для снимков требуется `--until` в формате RFC3339.

**Для работающих систем** выберите адреса сервисов одного кластера. Сохраните токены с правом чтения для `prometheus`, `loki` и `grafana` через `setup --connections`. Сохранённый токен используется только для того же сервиса и адреса, даже если адрес задан флагом без `--saved`. `OPENDEVOPS_PROMETHEUS_TOKEN`, `OPENDEVOPS_LOKI_TOKEN` и `OPENDEVOPS_GRAFANA_TOKEN` имеют приоритет и передаются на выбранные адреса. Перед подтверждением сверьте адреса. Используйте HTTPS без путей и учётных данных в URL; HTTP разрешён только для IP-адресов петлевого интерфейса.

```sh
opendevops plan --context lab --namespace staging --window 10m --limit 25 --prometheus https://metrics.example.org --loki https://logs.example.org --grafana https://grafana.example.org --run "Проверь выкатку, Prometheus, Loki и Grafana"
```

Для отдельной проверки телеметрии уберите `--context lab` и слово `выкатку`. Для сопоставления запросите все источники в одной группе. Prometheus и Loki нужны метки `namespace` и `pod`; Grafana — теги `namespace:staging` и `pod:NAME`. Имена подов могут использоваться повторно. Сверьте время. При `at_limit` сузьте окно (1–60 минут) или измените лимит на источник (1–100). При `no matching data` проверьте метки и временной диапазон.

## Terraform, OpenTofu и Ansible

**Проверьте сохранённые данные:**

```sh
opendevops terraform --file examples/iac/terraform.json --compare examples/iac/opentofu.json
opendevops opentofu --file examples/iac/opentofu-drift.json
opendevops ansible --file examples/ansible/failed.json
opendevops plan --terraform examples/iac/terraform.json --opentofu examples/iac/opentofu-drift.json --ansible examples/ansible/failed.json --run "Сравни Terraform и OpenTofu и проверь Ansible"
```

В первом сравнении совпадают все пять ресурсов. В последнем отчёте будет `IAC001`: при одинаковых суммарных показателях один ресурс совпадает, у трёх различаются последовательности действий, ещё по одному встречается только в одном из планов. У Ansible одна задача с изменениями, одна с ошибкой (`ANS001`) и одна с недоступным хостом (`ANS002`). Изменения сами по себе считаются информацией.

**Для своего проекта** подготовьте сохранённые планы в соответствующих инициализированных проектах с одинаковым состоянием и входными параметрами. Экспортируйте их в закрытый рабочий каталог. Для Ansible используйте доверенные инвентарь и плейбук с установленным модулем вывода `ansible.posix.json`. Команды подготовки данных выполняются вне OpenDevOps (Bash):

```sh
terraform show -json saved.tfplan > tf.json
tofu show -json saved.tofuplan > tofu.json
opendevops terraform --file tf.json --compare tofu.json
ANSIBLE_STDOUT_CALLBACK=ansible.posix.json ansible-playbook -i inventory site.yml --check > check.json
opendevops ansible --file check.json
```

Проверяйте и ошибки утилит, и отчёты. Для планов нужны `format_version` 1.x и `resource_changes`; для Ansible — именованные задачи с `plays[].tasks[].hosts`. Совпадение действий не гарантирует совпадения значений. Команды отчётов читают JSON, не применяют переданные планы и не запускают плейбуки.

## Argo CD и Flux

**Проверьте три снимка ресурсов контроллеров:**

```sh
opendevops gitops --kind argocd --namespace staging --name checkout --file examples/gitops/argocd-drift.json
opendevops gitops --kind flux --namespace staging --name checkout --file examples/gitops/flux-healthy.json
opendevops gitops --kind helmrelease --namespace staging --name checkout --file examples/gitops/helmrelease-stale.json
```

Ожидайте `GITOPS001` для несинхронизированного Application в Argo CD и устаревшего статуса HelmRelease в Flux. Kustomization готов. Для Argo CD нужны `Synced` и `Healthy`, для Flux — готовность текущего поколения без блокирующих условий.

**В кластере** используйте учётные данные `kubectl` с правом `get` для указанного объекта. Выберите пространство имён самого ресурса контроллера: оно может отличаться от пространства, куда развёрнуто приложение.

```sh
opendevops gitops --kind argocd --context lab --namespace argocd --name checkout
opendevops gitops --kind flux --context lab --namespace flux-system --name checkout
opendevops gitops --kind helmrelease --context lab --namespace staging --name checkout
```

Для `plan --snapshots DIR` назовите файлы `argocd.json`, `flux.json`, `helmrelease.json`. В общем плане используются одно значение `--name` и одно пространство имён. Чтобы выбрать оба ресурса Flux, упомяните и `Kustomization`, и `HelmRelease`.

## Облачные ВМ

**Проверьте снимки всех шести провайдеров**, затем выберите три в чате:

```sh
opendevops plan --cloud-snapshots examples/cloud --run --json "Проверь ВМ"
opendevops chat --provider offline --cloud-snapshots examples/cloud "Проверь Yandex Cloud, Selectel и VK Cloud"
```

После `yes` найдите в `inventory` количество ВМ по состояниям. В AWS, Azure, Yandex Cloud и Selectel есть ВМ со сбоями (`CLOUD001`). В VK Cloud есть неизвестное состояние (`CLOUD002`). В GCP остановленные и создаваемые ВМ сами по себе не вызывают срабатываний. Сравнивайте и число ВМ, и число срабатываний: каждое правило срабатывает не более одного раза на провайдера.

**Для работы с облаком** войдите под тем же пользователем ОС, который запускает OpenDevOps. В `setup --connections` выберите `aws`, `gcp`, `azure`, `yandex`, `selectel` или `vk`. Отдельно подтвердите вход через CLI или проверку выбранного профиля OpenStack. Для AWS введите `configure` для настройки SSO или `login` для входа. Профиль AWS без региона или проект GCP без зоны используется только для аутентификации в кластере. Для инвентаризации сохраните оба значения и выполните `opendevops plan --saved "Проверь ВМ"` либо укажите оба параметра, как в примерах ниже. В последнем столбце указано имя файла для [собственных снимков](../examples/cloud).

| Провайдер | Как настроить чтение | Снимок |
|---|---|---|
| AWS | AWS CLI v2: `aws configure sso --profile inventory`, затем `aws sso login --profile inventory`. Разрешите `ec2:DescribeInstanceStatus` в регионе. | `aws.json` |
| Google Cloud | `gcloud auth login`; выдайте `compute.instances.list` в проекте. Выберите зону. | `gcp.json` |
| Azure | `az login --tenant TENANT_ID`; укажите UUID подписки и группу ресурсов. Права Reader должны охватывать ВМ, сведения об их состоянии и связанные сетевые ресурсы. | `azure.json` |
| Yandex Cloud | `yc init`; выберите именованный профиль с ролью `compute.auditor` в каталоге. Укажите 20-символьный идентификатор каталога, а не его название. | `yandex.json` |
| Selectel | Возьмите настройки из RC-файла сервисного пользователя проекта. Нужна роль `compute.server.viewer`. В качестве региона укажите пул. | `selectel.json` |
| VK Cloud | Возьмите OpenRC v3 в разделе доступа к API проекта. Нужны разрешение `nova_view` и регион из файла. | `vk.json` |

Для **Selectel и VK Cloud** установите OpenStackClient 10.1 или новее. Создайте два разных профиля проектов в разделе `clouds:` пользовательского `clouds.yaml`. Для каждого укажите адрес аутентификации, домен пользователя, ID проекта и регион из настроек провайдера. Секреты храните в защищённом `secure.yaml` или аналогичном файле. Проверьте вход без запросов ввода: OpenDevOps запускает `openstack` из домашнего каталога и исключает переменные `OS_*`.

```sh
opendevops plan --aws-profile inventory --aws-region us-east-1 --run "Проверь AWS"
opendevops plan --gcp-project example-lab --gcp-zone us-central1-a --run "Проверь GCP"
opendevops plan --azure-subscription 11111111-2222-3333-4444-555555555555 --azure-group staging --run "Проверь Azure"
opendevops plan --yandex-profile lab --yandex-folder b1g0123456789abcdef0 --run "Проверь Yandex Cloud"
opendevops plan --selectel-cloud selectel-read --selectel-region ru-3 --run "Проверь Selectel"
opendevops plan --vk-cloud vk-read --vk-region RegionOne --run "Проверь VK Cloud"
```

Чтобы проверить несколько облаков, соберите нужные пары параметров в одной команде и запросите `Проверь ВМ`. Не смешивайте подключения к облакам с режимом снимков. На каждого провайдера допускается одна область проверки и до 100 ВМ. При превышении лимита сузьте область. Ошибка сбора не означает отсутствия ВМ. На работающей ВМ отдельно проверяйте приложение.

## Linux по SSH

**Сравните снимки** инцидента и исправного хоста:

```sh
opendevops plan --linux-snapshots examples/linux/incident --run "Проверь Linux"
opendevops plan --linux-snapshots examples/linux/healthy --run "Проверь Linux"
```

В первом примере служба завершилась ошибкой (`LNX001`), `/` занят на 95% (`LNX002`), время ожидания ресурсов повышено (`LNX003`). Во втором срабатываний нет. Для собственных снимков сохраните `service.txt`, `disk.txt` и `pressure.txt` в [форматах вывода штатных команд](ssh.md#interpret-results).

**Для подключения к хосту** используйте OpenSSH и пользователя без прав root, которому доступны systemd, GNU `df` и `/proc/pressure` без `sudo`. Сверьте отпечаток ключа сервера по независимому каналу. Добавьте проверенную запись в отдельный `known_hosts`, указав точное имя хоста или `[host]:port` для нестандартного порта. Если ключ пользователя защищён паролем, заранее загрузите его в SSH-агент.

```sh
opendevops plan --ssh-host app.example.org --ssh-user monitor --ssh-port 22 --known-hosts "$HOME/.ssh/monitor_hosts" --identity "$HOME/.ssh/monitor" --service nginx.service --run "Проверь Linux"
```

Используйте реальное имя хоста или IP и полные пути к файлам. Псевдонимы из конфигурации SSH не применяются. Без `--service` общий запрос к Linux проверяет диск и ожидание ресурсов. PSI `some avg60` показывает долю времени за 60 секунд, когда хотя бы одна задача ждала ресурс. Пороги: CPU — 50%, память или ввод-вывод — 10%, заполнение корневой файловой системы — 90%. На SSH-команду отводится 15 секунд. Отсутствие файла PSI приводит к ошибке этой проверки.

## Команда специалистов и MCP

**Распределите расследование** между специалистами:

```sh
opendevops team --allow pods,events,releases,disk --budget 4 --snapshots examples/rollout --namespace staging --linux-snapshots examples/linux/incident --run "Проверь выкатку и диск"
```

Проверьте четыре шага и введите `yes`. Специалист по выкатке сообщит о `POD001`, `POD003`, `HELM001`, специалист по Linux — о `LNX002`. Координатор сохраняет противоречивые сигналы. Остальные роли отвечают за телеметрию, инфраструктуру, облака и рабочее окружение. Для подробностей используйте `plan`. Для работающих систем замените параметры снимков на параметры подключения.

Каждая выбранная проверка должна входить в `--allow`. Все проверки вместе должны укладываться в `--budget` (по умолчанию 12, диапазон 1–32). Если модель настроена, для отдельных пояснений добавьте перед запросом `--provider local --ask "Какие данные стоит перепроверить?"`. Каждый специалист получит свою сводку срабатываний.

**Подключите MCP-клиент.** Настройте сервер stdio с абсолютным путём к исполняемому файлу и такими аргументами, заменив каталог примера:

```json
{
  "command": "/usr/local/bin/opendevops",
  "args": ["mcp", "--serve", "--allow", "disk,pressure", "--linux-snapshots", "/path/to/OpenDevOps/examples/linux/incident", "--budget", "2"]
}
```

Запуск процесса разрешает перечисленные операции чтения снимков. Вызовите `inspect_linux` с `{"checks":["disk"]}`. Ожидайте `{"role":"linux","checks":["disk"],"rules":{"LNX002":1}}`. В бюджете останется одна проверка. Сервер читает только локальные файлы и не принимает `--saved`. Настройка клиента и пример с двумя ролями есть в [руководстве по MCP](mcp.ru.md).

## Инциденты и масштабирование

**Воспроизведите инцидент с нехваткой реплик** по примеру с `scale.json`:

```sh
opendevops incident --snapshots examples/rollout --namespace staging --deployment checkout --from 2 --to 3 --allow pods,events,releases,prometheus,loki --until 2026-01-15T12:15:00Z --run "Проверь выкатку, Prometheus и Loki"
```

Подтвердите чтение. Ожидайте `diagnosed`: задано две реплики, на одну меньше цели. У пода также закончилась память. Добавление реплики не исправит лимит памяти. В режиме снимков изменение недоступно.

**Для диагностики в кластере** нужны `get` для указанного `deployments/scale` и права на получение списков подов и событий в пространстве имён:

```sh
opendevops incident --context lab --namespace staging --deployment checkout --from 2 --to 3 --allow pods,events --run "Проверь Kubernetes"
```

`yes` разрешает только чтение. `--from` — ожидаемое значение `spec.replicas`, независимо от числа готовых подов. Используйте два разных числа от 1 до 100. Уточните, управляет ли этим значением автоскейлер или GitOps-контроллер. Для записи дополнительно нужно право `patch` для этого Scale.

**Выберите один вариант**, если требуется изменить число реплик:

1. Чтобы посмотреть план масштабирования, выполните `opendevops change scale --context lab --namespace staging --name checkout --from 2 --to 3`. Добавьте `--run`, чтобы прочитать текущее состояние и перейти к подтверждению. По умолчанию программа формирует патч сама. Варианты `--engine terraform` (Terraform 1.x) и `--engine ansible` (ansible-core 2.20+ на Unix) используют встроенный локальный шаблон. Проверенный патч отправляется только через `kubectl`.
2. Для диагностики, отдельного подтверждения и повторных проверок выполните:

```sh
opendevops incident --context lab --namespace staging --deployment checkout --from 2 --to 3 --allow pods,events --budget 4 --run --remediate "Проверь Kubernetes"
```

Две проверки в два прохода расходуют четыре единицы бюджета. После `yes` изучите результаты. В обоих вариантах проверьте цель, UID, версию ресурса, число реплик, срок и условия восстановления. **Запись разрешает только `approve ` с полным новым ID из 64 символов, введённым в течение пяти минут.** Повторное `yes` отклоняет запись. Перед заменой `spec.replicas` сервер проверяет UID, версию и старое число реплик.

`verified` подтверждает заданное число реплик. Для инцидента сравните `before`, `after` и `rule_delta` в выводе `--json`. Отдельно проверьте готовность:

```sh
kubectl --context lab -n staging rollout status deployment/checkout --timeout=2m
```

## Восстановление

Проверьте код завершения и файл `changes.jsonl` рядом с `config.json`, путь к которому показывает `opendevops setup --status`. Сопоставьте ID плана с локальным отчётом. Для инцидента со статусом `incomplete` проверьте и `change.status`: повторный сбор мог завершиться ошибкой уже после успешного изменения.

**Если масштабирование прервалось или результат неизвестен**, сначала прочитайте состояние нужного ресурса:

```sh
kubectl --context lab -n staging get deployments.apps checkout --subresource=scale -o json
```

- `stale` или `expired`: сопоставьте UID, версию и `spec.replicas`, проверьте действия контроллеров и начните новое согласование.
- `rolled_back`: после подтверждённой записи и ошибки контрольного чтения обратный патч проверил точные UID, версию и число реплик после записи. Новое чтение подтвердило восстановление. Код завершения всё равно `2`.
- `write_uncertain`, `rollback_skipped`, `rollback_uncertain` или незавершённые `write_started` / `rollback_started`: перед дальнейшими действиями сверьте текущее состояние с отчётом и журналом аудита кластера. Не повторяйте запись вслепую. При аварийном завершении процесса восстановление не запускается.
- Если позже нужно отменить подтверждённое изменение, тот же Deployment по-прежнему запрашивает три реплики, а нужны две, посмотрите план `opendevops change scale --context lab --namespace staging --name checkout --from 3 --to 2`. Получите новое подтверждение с `--run`. См. [восстановление после масштабирования](changes.md#3-verify-or-recover).

**Публикация черновика PR прервалась:** при `branch_uncertain`, `commit_uncertain`, `draft_uncertain` или незавершённом этапе публикации проверьте предложенную ветку, коммит и открытые PR в GitHub относительно проверенного базового SHA. Перед закрытием черновика или удалением ветки проверьте, не появились ли новые изменения. Автоматического повтора или отмены публикации нет.

**Обновление CLI не удалось:** верните предыдущий проверенный исполняемый файл или установите прежний проверенный пакет (`sudo apt install --allow-downgrades ./PREVIOUS.deb`). Верните предыдущие версии в CI и повторите автономную проверку. Сохраните настройки, сессии и журнал аудита.

## Решение проблем

| Симптом | Что проверить |
|---|---|
| Запускается другая версия или команда не найдена | Выполните `type -a opendevops` или `Get-Command opendevops -All`. Сверьте ОС, архитектуру и `PATH`. Если контрольные суммы расходятся, заново скачайте файл и список сумм одного выпуска. |
| Инструмент не найден или выбрана другая копия | Выполните `opendevops setup --tools`, запустите утилиту от того же пользователя ОС, затем задайте или сбросьте путь. Запускайте `opendevops setup` в терминале: CI, конвейеры и режим JSON пропускают автоматическую настройку. |
| Конфигурация повреждена или хранилище ключей недоступно | Сделайте резервную копию `config.json` и восстановите исправный файл либо переместите только этот файл и повторите настройку. Разблокируйте хранилище ОС или передайте `OPENAI_API_KEY` для запуска без интерактивного сеанса. |
| Ошибка модели | Проверьте `setup --status`, адрес локального сервера и точный ID. Для OpenAI при 401/403 проверьте источник ключа и доступ к модели, при 429 — квоту и частоту запросов. Чтобы получить локальный отчёт, повторите команду без `--ask`. |
| Пустой патч, некорректный JSON или входные данные больше 2 МиБ | Проверьте `git status --short` и `git merge-base origin/main HEAD`. Загрузите историю. Сузьте выборку на стороне источника, сохранив целые блоки патча и документы JSON. |
| `Forbidden` или неполный отчёт | Выполните `kubectl --context lab auth can-i list pods -n staging` и повторите для `events`. Найдите в `steps` шаги `failed` или `skipped`. Проверьте учётные данные, область проверки и сеть. Большинству внешних утилит на чтение даётся 30 секунд, GET-запросам телеметрии — 10 секунд. |
| Ошибка проверки ключа SSH | Сверьте точный хост, порт, доверенную запись и права на файл ключа. Прежде чем обновлять доверенную запись, независимо подтвердите смену ключа. |
| `engine_failed` | Проверьте `kubectl version --client -o json`, `terraform version -json` или `ansible-playbook --version` и доступ к закрытому временному каталогу. После исправления ошибки снова просмотрите план. |

Для воспроизводимого обращения в поддержку укажите версию CLI, ОС, архитектуру, код завершения и искусственные входные данные. Уберите учётные данные, внутренние пути и имена ресурсов. См. [диагностику неполадок](troubleshooting.md) и [каталог правил](evaluations.md).
