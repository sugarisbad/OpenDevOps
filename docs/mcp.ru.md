# Как подключить OpenDevOps к клиенту MCP

**Руководство для нативной версии 3.1.0.** Сверьтесь с [матрицей режимов](features.ru.md). В [частной панели](operations.ru.md) доступна ограниченная часть команд.


[База знаний](README.ru.md) · [English](mcp.md) · [Команды специалистов](team.md) · [Справочник CLI](manual.ru.md#mcp)

Попросите своего помощника проверить снимки развёртывания и состояния Linux-сервера. В примере **два инструмента, пять разрешённых проверок и бюджет на шесть проверок**. Готовые файлы позволяют пройти все шаги в Windows, macOS или Linux без доступа к кластеру.

Выберите клиент: [OpenCode V2](#opencode-v2) · [VS Code](#vs-code-с-github-copilot) · [Claude Desktop](#claude-desktop) · [Codex](#codex-cli-или-расширение-для-ide) · [Свой клиент](#6-проверьте-подключение-без-сети-или-напишите-свой-клиент)

**Model Context Protocol (MCP)** — протокол, по которому приложение узнаёт, какие инструменты доступны, какие аргументы они принимают и как их вызвать. Ваше приложение выступает клиентом. Оно запускает `opendevops mcp --serve` **отдельным процессом** и обменивается с ним JSON через стандартные потоки ввода и вывода (stdio). Порт и URL не нужны, заранее запускать службу не требуется. На вопрос про MCP чат OpenDevOps покажет инструкцию. Сам чат не обслуживает это подключение.

OpenDevOps v3.1.0 читает **только локальные снимки** и возвращает число срабатываний по каждому правилу. Для проверки снимков серверу не нужны модель, ключ API, SSH или утилиты облачных провайдеров. Клиент может передавать ваш запрос и результаты своей модели. Права на другие инструменты, например командную оболочку, задаются отдельно. Чтобы ограничить диагностику вызовами MCP, отключите остальные инструменты в клиенте.

## 1. Подготовьте программу и примеры

Вам понадобятся [установленная утилита](../README.ru.md) и копия репозитория или распакованный архив исходного кода той же версии. Проверьте пути из корня репозитория. Если есть только исходники, сначала соберите программу с Go 1.26 или новее: `go build -o ./opendevops ./cmd/opendevops` (Windows: `go build -o .\opendevops.exe ./cmd/opendevops`). Далее вместо установленной команды используйте этот файл.

**macOS / Linux**

```sh
command -v opendevops
opendevops version
opendevops mcp --help
pwd -P
ls examples/rollout examples/linux/incident
```

**Windows PowerShell**

```powershell
(Get-Command opendevops.exe).Source
opendevops.exe version
opendevops.exe mcp --help
Resolve-Path .\examples\rollout, .\examples\linux\incident
```

Проверьте, что версия — `opendevops 3.1.0`, в справке есть `--serve` и `--allow`, а в каталогах — следующие файлы:

| Каталог | Файлы для примера |
|---|---|
| [examples/rollout](../examples/rollout) | `pods.json`, `events.json`, `releases.json` для пространства имён `staging` |
| [examples/linux/incident](../examples/linux/incident) | `disk.txt`, `pressure.txt` |

В выбранном примере замените **все три пути**. Укажите абсолютные пути в той среде, где клиент запускает процессы, в том числе в WSL, на удалённой машине или в контейнере. У графического приложения `PATH` и рабочий каталог могут отличаться от терминала.

- В примерах для Unix используются `/usr/local/bin/opendevops` и `/home/alex/OpenDevOps`. В macOS репозиторий может находиться в `/Users/alex/OpenDevOps`.
- В JSON для Windows пишите `"C:\\Tools\\opendevops.exe"` и `"C:\\Work\\OpenDevOps\\examples\\rollout"`. В PowerShell и строках TOML в одинарных кавычках обратную косую черту удваивать не нужно: `'C:\Tools\opendevops.exe'`. Чтобы запустить программу по пути в кавычках в PowerShell, используйте `& 'C:\Program Files\OpenDevOps\opendevops.exe' version`.
- Каждый аргумент занимает один элемент массива, даже если в пути есть пробелы. Не добавляйте внутрь строки кавычки для командной оболочки и не рассчитывайте на подстановку `~` или `$HOME`.

## 2. Настройте один клиент

Добавьте запись `opendevops` к существующим настройкам. **Запуск процесса разрешает перечисленные операции чтения** без дополнительных вопросов со стороны OpenDevOps. Сам клиент может запросить подтверждение. Процесс работает не более пяти минут, поэтому сразу после подключения переходите к шагу 3.

### OpenCode V2

1. Откройте `opencode.jsonc` в проекте или `~/.config/opencode/opencode.jsonc` для всех проектов. Используйте `mcp.servers` и один массив `command` с путём к программе и всеми аргументами.
2. Сохраните запись. `protocol: "legacy"` выбирает классическую процедуру подключения MCP, которую поддерживает OpenDevOps. При `codemode: false` инструменты доступны напрямую.

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "opendevops": {
        "type": "local",
        "protocol": "legacy",
        "codemode": false,
        "command": [
          "/usr/local/bin/opendevops", "mcp", "--serve",
          "--allow", "pods,events,releases,disk,pressure",
          "--snapshots", "/home/alex/OpenDevOps/examples/rollout",
          "--namespace", "staging",
          "--linux-snapshots", "/home/alex/OpenDevOps/examples/linux/incident",
          "--budget", "6"
        ]
      }
    }
  }
}
```

3. OpenCode применит настройки при сохранении. Запустите `opencode mcp list` из проекта или откройте `/mcps` и найдите `opendevops` → `connected`. Имена для прямого вызова — `opendevops_inspect_linux` и `opendevops_inspect_rollout`. Если оставили стандартный режим Code Mode, ищите `tools.opendevops.inspect_linux` и `tools.opendevops.inspect_rollout`.

[Настройки OpenCode](https://opencode.ai/docs/config) · [Серверы MCP и выбор протокола](https://opencode.ai/docs/mcp-servers)

### VS Code с GitHub Copilot

1. В чате выберите среду **Copilot**. Для управления серверами текущего сеанса откройте **Chat: Open Customizations → MCP Servers**.
2. Для личных настроек откройте `~/.copilot/mcp-config.json` (или `$COPILOT_HOME/mcp-config.json`, если переменная задана). Для одной рабочей области используйте `.mcp.json` в её корне. Оба файла используют `mcpServers`.

```json
{
  "mcpServers": {
    "opendevops": {
      "type": "stdio",
      "command": "/usr/local/bin/opendevops",
      "args": [
        "mcp", "--serve", "--allow", "pods,events,releases,disk,pressure",
        "--snapshots", "/home/alex/OpenDevOps/examples/rollout",
        "--namespace", "staging",
        "--linux-snapshots", "/home/alex/OpenDevOps/examples/linux/incident",
        "--budget", "6"
      ],
      "tools": ["inspect_rollout", "inspect_linux"]
    }
  }
}
```

3. Откройте новый сеанс Copilot. Если появится запрос доверия, проверьте команду запуска. Откройте **MCP: List Servers** и проверьте доступные в этом сеансе инструменты. Если позже разрешите ещё одну роль, обновите и `tools`.

Если у вас уже есть конфигурация старой среды **Local** в `.vscode/mcp.json`, замените в примере `mcpServers` на `servers`, сохраните `type`, `command` и `args` и уберите `tools`. Не регистрируйте один сервер дважды. [Справочник по настройке VS Code](https://code.visualstudio.com/docs/agents/reference/mcp-configuration)

### Claude Desktop

1. В меню настольного приложения откройте **Settings → Developer → Edit Config**. Откроется файл `claude_desktop_config.json` из `%APPDATA%\Claude` в Windows, `~/Library/Application Support/Claude` в macOS или `~/.config/Claude` в Linux.
2. Добавьте следующую запись. Здесь указаны пути для Windows. В Unix подставьте три пути из шага 1.

```json
{
  "mcpServers": {
    "opendevops": {
      "command": "C:\\Tools\\opendevops.exe",
      "args": [
        "mcp", "--serve", "--allow", "pods,events,releases,disk,pressure",
        "--snapshots", "C:\\Work\\OpenDevOps\\examples\\rollout",
        "--namespace", "staging",
        "--linux-snapshots", "C:\\Work\\OpenDevOps\\examples\\linux\\incident",
        "--budget", "6"
      ]
    }
  }
}
```

3. Полностью закройте и снова запустите Claude Desktop. В чате откройте **Connectors → Manage connectors → opendevops** и проверьте наличие двух инструментов. [Официальная инструкция для локальных серверов](https://modelcontextprotocol.io/docs/develop/connect-local-servers)

### Codex CLI или расширение для IDE

1. Откройте `~/.codex/config.toml` на машине с Codex или `.codex/config.toml` в доверенном проекте.
2. Добавьте одну таблицу TOML. В Windows удобно использовать строки в одинарных кавычках: `command = 'C:\Tools\opendevops.exe'` и `'C:\Work\OpenDevOps\examples\rollout'` в `args`.

```toml
[mcp_servers.opendevops]
command = "/usr/local/bin/opendevops"
args = [
  "mcp", "--serve", "--allow", "pods,events,releases,disk,pressure",
  "--snapshots", "/home/alex/OpenDevOps/examples/rollout",
  "--namespace", "staging",
  "--linux-snapshots", "/home/alex/OpenDevOps/examples/linux/incident",
  "--budget", "6"
]
```

3. Начните новый сеанс Codex и проверьте `/mcp`. Список инструментов может загрузиться из кеша ещё до запуска процесса, поэтому проверьте подключение реальным вызовом ниже. [Настройка MCP в Codex](https://developers.openai.com/codex/extend/mcp)

## 3. Выполните первые проверки

У этого сервера должны появиться ровно два инструмента: **`inspect_linux` и `inspect_rollout`**. Клиент может добавить к именам префикс. Отправляйте запросы **по очереди**. Проверяйте сам вызов инструмента, а не только ответ помощника.

> Используй только MCP-сервер OpenDevOps. Один раз вызови `inspect_linux` с `{"checks":["disk"]}`. Покажи полученный JSON. Не запускай команды оболочки.

Инструмент возвращает один текстовый элемент с JSON:

```json
{"role":"linux","checks":["disk"],"rules":{"LNX002":1}}
```

`LNX002` означает, что файловая система с корневым каталогом `/` заполнена как минимум на 90%. Число `1` — количество срабатываний, а не процент. Осталось пять проверок.

> Один раз вызови `inspect_rollout` с `{"checks":["pods","events","releases"]}`. Покажи число срабатываний по каждому правилу. Что стоит проверить, прежде чем считать развёртывание причиной сбоя?

```json
{"role":"rollout","checks":["pods","events","releases"],"rules":{"HELM001":1,"POD001":1,"POD003":1}}
```

> Теперь один раз вызови `inspect_linux` с `{"checks":["disk","pressure"]}`. Сопоставь результаты с предыдущими. Какие выводы можно сделать о причине сбоя?

```json
{"role":"linux","checks":["disk","pressure"],"rules":{"LNX002":1,"LNX003":1}}
```

В примерах видны неудачный релиз Helm, перезапуски контейнера или цикл аварийных завершений, завершение из-за нехватки памяти, а также предупреждения о заполнении диска и нехватке ресурсов Linux. По этим данным нельзя установить, что под работал именно на этом узле или что один сбой вызвал другой. См. [каталог правил](evaluations.md). Пустой `rules` означает, что в выбранных данных не было совпадений, но не гарантирует исправность системы.

**Бюджет:** `1 + 3 + 2 = 6`. Повторная проверка `disk` тоже расходует бюджет. Следующая проверка завершится ошибкой, даже если сервер ещё отвечает на `ping`. Переподключитесь, чтобы запустить новый процесс с полным бюджетом.

## 4. Выберите доступные клиенту проверки

При запуске задайте `--serve`, один список `--allow` с уникальными именами проверок через запятую без пробелов и входные данные для каждой разрешённой проверки. Клиент увидит только роли, для которых разрешена хотя бы одна проверка. У каждого вызова **единственный аргумент** `checks` — непустой массив разрешённых для этой роли имён без повторений. Клиент не может выбирать пути, пространства имён, запросы, учётные записи или адреса служб.

| Инструмент | Возможные проверки | Параметры запуска |
|---|---|---|
| `inspect_rollout` | `pods`, `events`, `releases`, `argocd`, `flux`, `helmrelease` | `--snapshots DIR --namespace NS` (по умолчанию `default`); для [GitOps](infrastructure.md) добавьте `--name NAME`. Вместе с `events` указывайте `pods` и в `--allow`, и в вызове. |
| `inspect_telemetry` | `prometheus`, `loki`, `grafana` | `--snapshots DIR --namespace NS --until RFC3339`. Для [примера](observability.md) укажите `staging` и `2026-01-15T12:15:00Z`. По умолчанию `--window` равен `15m` (1–60 полных минут), `--limit` — 50 на источник (1–100). |
| `inspect_infrastructure` | `terraform`, `opentofu`, `ansible` | Соответствующие [JSON-файлы](infrastructure.md): `--terraform FILE`, `--opentofu FILE`, `--ansible FILE`. Чтобы сравнить два плана, запросите их в одном вызове. |
| `inspect_cloud` | `aws`, `gcp`, `azure`, `yandex`, `selectel`, `vk` | `--cloud-snapshots DIR` с [данными о виртуальных машинах](cloud.md), например `aws.json`. |
| `inspect_linux` | `service`, `disk`, `pressure` | `--linux-snapshots DIR` с [выводом команд](ssh.md#interpret-results), например `disk.txt`. |

В каталогах имена файлов имеют вид `<проверка>.json`, для Linux — `<проверка>.txt`. Сервер не обращается к работающим системам, не проверяет Git и Docker, не запускает команды оболочки, не вносит исправления и не выполняет развёртывания. Ресурсы и шаблоны запросов MCP недоступны. Результаты не содержат исходных данных и идентификаторов ресурсов. Сервер не переносит наблюдения между вызовами и не связывает данные разных ролей. Для совместной диагностики используйте [team](team.md), для подробного локального отчёта — [plan](planning.md).

- `--budget` общий для всех инструментов одного процесса (по умолчанию 12, диапазон 1–32). Некорректные запросы и запросы сверх бюджета ничего не расходуют. Принятые проверки списываются в полном объёме даже при ошибке чтения или отмене. При ошибке частичных результатов нет.
- Одновременно допускается один активный вызов. Лимиты: 16 принятых вызовов, 30 секунд на вызов, пять минут на процесс, 256 входящих сообщений и 16 КиБ на сообщение. Лимиты действуют в пределах процесса; клиент может запустить новый. Закончив работу, отключите соединение и удалите или отключите запись в настройках.

## 5. Подготовьте свежие снимки

Соберите данные сами **вне MCP**. Здесь снимок — файл с выводом источника, а не сохранённый [сеанс чата](sessions.md). Работайте в закрытом каталоге вне репозитория и синхронизируемых папок. Выгрузки могут содержать настройки приложений, секреты, текст журналов и идентификаторы. Выбирайте только необходимые проверки. Используйте обычные локальные файлы размером до 2 МиБ каждый и не меняйте их до конца сеанса: сервер читает их при вызове.

**Только диск Linux.** На проверяемом узле Linux выполните в Bash команды ниже. Нужен GNU `df`. При успехе вы увидите путь к новому каталогу:

```bash
(
  set -e
  umask 077
  snap=$(mktemp -d)
  LC_ALL=C /usr/bin/df -Pk / > "$snap/disk.txt"
  printf '%s\n' "$snap"
)
```

Если клиент работает на другой машине, перенесите в закрытый каталог на ней только `disk.txt` по защищённому каналу. Замените прежние аргументы после пути к программе на `mcp --serve --allow disk --linux-snapshots /absolute/private/directory --budget 1`, по одному аргументу на элемент массива. Переподключитесь и запросите `disk`. Должен быть доступен только `inspect_linux`. Теперь ответ зависит от вашего снимка.

**Kubernetes и Helm.** Понадобится доступ на чтение. Замените `lab` и `staging` на нужные контекст и пространство имён. Команды экспорта обращаются к кластеру. Выполните их в Bash:

```bash
(
  set -e
  umask 077
  snap=$(mktemp -d)
  kubectl --context lab -n staging get pods -o json > "$snap/pods.json"
  kubectl --context lab -n staging get events --field-selector=involvedObject.kind=Pod,type=Warning -o json > "$snap/events.json"
  helm list --kube-context lab -n staging --deployed --failed --pending -o json > "$snap/releases.json"
  printf '%s\n' "$snap"
)
```

Используйте выгрузку, только если все команды успешно завершились. Локально проверьте размеры файлов, пространство имён и время сбора. Для проверки только этого развёртывания укажите после `mcp --serve` параметры `--allow pods,events,releases --snapshots /absolute/new/directory --namespace staging --budget 3`. Уберите аргументы Linux и обновите фильтр инструментов в клиенте, если он задан. Переподключитесь, повторите запрос к `inspect_rollout`, затем отключитесь и удалите закрытые копии, когда они больше не нужны. Для следующей выгрузки создайте новый каталог, чтобы не менять файлы работающего сервера.

## 6. Проверьте подключение без сети или напишите свой клиент

Для этой проверки помощник не нужен. Из корня репозитория запустите программу из шага 1:

```sh
opendevops mcp --serve --allow pods,events,releases,disk,pressure --snapshots examples/rollout --namespace staging --linux-snapshots examples/linux/incident --budget 6
```

Сначала в терминале ничего не появится: сервер ждёт ввода. Передавайте в stdin **по одному объекту JSON-RPC 2.0 в кодировке UTF-8 на строку**. После каждой строки нажимайте Enter. Перед уведомлением дождитесь ответа с ID 1. На уведомление ответа нет. Перед вызовом инструмента дождитесь ответа с ID 2.

```jsonl
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"check","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"inspect_linux","arguments":{"checks":["disk"]}}}
```

Проверьте, что `serverInfo.name` равен `opendevops`, есть поле `capabilities.tools`, в `result.tools` две схемы, а в последнем ответе `result.isError: false`. Разберите `result.content[0].text` как JSON — получите первый результат из шага 3. Для завершения закройте stdin (Ctrl+D в Unix; Ctrl+Z и Enter в Windows).

В собственном клиенте запустите программу с перенаправленными stdin и stdout, отдельно читайте stderr и используйте уникальные строковые или целочисленные ID запросов. Поддерживаемые версии протокола: `2025-11-25`, `2025-06-18`, `2025-03-26`, `2024-11-05`. Также доступны `ping` и `notifications/cancelled`. Отменённый вызов может остаться без ответа. См. [пример интеграции с официальным Python SDK](../scripts/test-mcp.py). Если у вас уже есть Python 3.11+ и [версия SDK из CI](../.github/workflows/mcp-integration.yml), запустите `python scripts/test-mcp.py /absolute/path/to/opendevops` для проверки списка инструментов, результатов, отказов и исчерпания бюджета без сети.

## Устранение неполадок

| Симптом | Что проверить |
|---|---|
| Сервер не виден или `ENOENT` | Проверьте файл настроек клиента, вложенность полей и машину, где запускается процесс. Там же запустите указанный файл с `mcp --help`. Проверьте экранирование путей, права и расширение `.exe` в Windows. |
| Процесс сразу завершается или соединение не устанавливается | Проверьте журнал сервера в клиенте (stderr). Нужны `--serve`, один `--allow` и параметры соответствующих снимков. Используйте stdio и классическую инициализацию через `initialize`. В stdout не должно быть приветствий. |
| Сервер подключён, но нет нужного инструмента | Проверьте `--allow`, фильтры, права и кеш инструментов клиента. При выдаче списка инструментов сервер проверяет разрешения, но ещё не читает файлы. После изменения команды переподключитесь. |
| `Invalid parameters` или `Tool call in progress` | Передайте только `checks` с уникальными именами из схемы этого инструмента. Дождитесь окончания предыдущего вызова. |
| `Tool call failed` | Проверьте остаток бюджета, лимит в 16 вызовов, наличие `pods` вместе с `events`, имена, форматы и размеры файлов, права доступа. Для подробностей проверьте те же файлы локально через `plan --run`. Если файла нет, сервер не обращается к работающей системе. |
| `MCP session stopped` или разрыв соединения | Проверьте, не истекли ли пять минут, не превышены ли число сообщений и длина строки. Проверьте аргументы и запустите новый процесс сервера через клиент. |
