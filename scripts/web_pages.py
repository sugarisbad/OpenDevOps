"""Render crawlable tool pages, including the link targets used by the offline UI."""

from html import escape
import json
from string import Template

ORIGIN = "https://app.opsmith.ru"
KEY = "7937d8f8b20c4115bc0a609819b452a7"
ROUTES = {"infra": "", "ci": "github-actions/", "cluster": "kubernetes-helm/", "plan": "terraform/"}
SERVICES = {"infra": "kubernetes", "ci": "ci-cd", "cluster": "kubernetes-audit", "plan": "infrastructure-as-code"}

COPY = {
    "ru": {
        "infra": {
            "tab": "Кластер", "heading": "Конструктор Kubernetes",
            "title": "Конструктор Kubernetes и K3s для Terraform | OpenDevOps",
            "intro": "Соберите проект в ZIP. Запустите Terraform там, где есть доступ к облаку.",
            "description": "Соберите Terraform-проект для AWS, Google Cloud, Azure, Selectel или VK Cloud. Для Yandex Cloud получите план ресурсов и оценку стоимости кластера.",
            "question": "Что входит в проект кластера?",
            "answer": "Выберите облако и тип кластера. В ZIP войдут main.tf и .gitignore, а для K3s ещё и сценарий Ansible bootstrap.yml. Проверьте версию Kubernetes в выбранном регионе. Для Yandex Cloud вместо ZIP вы получите план в JSON. Сайт не создаёт платные ресурсы.",
            "help": "Настройка Kubernetes в OPSMITH",
        },
        "ci": {
            "tab": "GitHub Actions", "heading": "Где упала сборка?",
            "title": "Проверка сборок GitHub Actions по jobs.json | OpenDevOps",
            "intro": "Выберите jobs.json, чтобы увидеть, какие задачи и шаги завершились с ошибкой.",
            "description": "Найдите сбой в GitHub Actions по файлу jobs.json. Посмотрите, какая задача упала и на каком шаге. Файл остаётся в браузере, доступ к репозиторию не нужен.",
            "question": "Как получить jobs.json для проверки?",
            "answer": "Откройте нужный запуск в GitHub Actions и скопируйте число после /actions/runs/ из адресной строки. Подставьте его вместо RUN_ID в команду GitHub CLI. Выполните её в каталоге репозитория и выберите сохранённый jobs.json. Полный лог сборки не нужен.",
            "help": "Настройка CI/CD в OPSMITH",
        },
        "cluster": {
            "tab": "Kubernetes + Helm", "heading": "Проверка деплоя",
            "title": "Диагностика Kubernetes и релизов Helm | OpenDevOps",
            "intro": "Выберите выгрузки подов, событий и релизов Helm из одного пространства имён.",
            "description": "Проверьте деплой Kubernetes по данным kubectl и Helm. Сопоставьте сбои подов с событиями и релизами без подключения сайта к кластеру.",
            "question": "Как сопоставить события Kubernetes с релизом Helm?",
            "answer": "Замените NS в трёх командах на одно и то же пространство имён. Сохраните файлы сразу после сбоя, пока события ещё доступны. Укажите это же имя в поле Namespace. На примере можно увидеть, как связаны CrashLoopBackOff и предыдущее завершение контейнера с OOMKilled.",
            "help": "Аудит Kubernetes в OPSMITH",
        },
        "plan": {
            "tab": "Terraform", "heading": "Что изменит Terraform?",
            "title": "Анализ плана Terraform и сравнение с OpenTofu | OpenDevOps",
            "intro": "Выберите план Terraform. Для сравнения добавьте план OpenTofu.",
            "description": "Посмотрите, какие ресурсы Terraform создаст, изменит, заменит или удалит. Сравните с планом OpenTofu в браузере, не загружая JSON на сервер.",
            "question": "Как подготовить план Terraform для анализа?",
            "answer": "Сохраните план командой terraform plan -out=PLAN и преобразуйте его в JSON через terraform show. Для сравнения подготовьте второй файл через tofu show из плана той же конфигурации. JSON может содержать секреты. Обрабатывайте его локально и не добавляйте в Git.",
            "help": "Инфраструктура как код в OPSMITH",
        },
    },
    "en": {
        "infra": {
            "tab": "Cluster", "heading": "Kubernetes project builder",
            "title": "Kubernetes and K3s Terraform project builder | OpenDevOps",
            "intro": "Build a ZIP, then run Terraform where you have cloud access.",
            "description": "Generate a Terraform project for AWS, Google Cloud, Azure, Selectel or VK Cloud. Preview resources and estimate cluster costs for Yandex Cloud.",
            "question": "What does the cluster project include?",
            "answer": "Choose a provider and cluster type. The ZIP includes main.tf and .gitignore, plus the Ansible playbook bootstrap.yml for K3s. Check that the selected region supports your Kubernetes version. Yandex Cloud returns a JSON preview instead of a ZIP. The site creates no billable resources.",
            "help": "Kubernetes setup by OPSMITH",
        },
        "ci": {
            "tab": "GitHub Actions", "heading": "Where did the build fail?",
            "title": "Check GitHub Actions failures with jobs.json | OpenDevOps",
            "intro": "Choose jobs.json to see which jobs and steps failed.",
            "description": "Find failed jobs and steps in a GitHub Actions run. Read jobs.json locally in your browser without giving the site access to your repository.",
            "question": "How do I export jobs.json?",
            "answer": "Open the workflow run in GitHub Actions. Copy the number after /actions/runs/ in the URL and replace RUN_ID in the GitHub CLI command. Run it in your repository and select the saved jobs.json. You can check the steps without sharing the full build log.",
            "help": "CI/CD setup by OPSMITH",
        },
        "cluster": {
            "tab": "Kubernetes + Helm", "heading": "Check a deployment",
            "title": "Kubernetes and Helm deployment diagnostics | OpenDevOps",
            "intro": "Choose exports of pods, events and Helm releases from the same namespace.",
            "description": "Match Kubernetes pod failures to events and Helm releases using local JSON exports. Diagnose a deployment without connecting the site to your cluster.",
            "question": "How do I match Kubernetes events with a Helm release?",
            "answer": "Replace NS in all three commands with the same namespace. Export the files soon after the failure while events are still available. Enter that namespace in the form. The example shows how a CrashLoopBackOff relates to a previous OOMKilled termination.",
            "help": "Kubernetes audits by OPSMITH",
        },
        "plan": {
            "tab": "Terraform", "heading": "What will Terraform change?",
            "title": "Terraform plan analyzer and OpenTofu comparison | OpenDevOps",
            "intro": "Choose a Terraform plan. Add an OpenTofu plan to compare them.",
            "description": "Review Terraform resource creations, updates, replacements and deletions. Compare an OpenTofu plan in your browser without uploading either JSON file.",
            "question": "How do I prepare a Terraform plan?",
            "answer": "Save a plan with terraform plan -out=PLAN, then convert it to JSON with terraform show. For a comparison, use tofu show on a plan for the same configuration. Plan JSON may contain secrets. Keep it local and out of Git.",
            "help": "Infrastructure as code by OPSMITH",
        },
    },
}


def render_pages(web, out):
    template = Template((web / "index.html").read_text(encoding="utf-8"))
    urls = []
    for lang, pages in COPY.items():
        en = lang == "en"
        prefix = "/en/" if en else "/"
        for key, page in pages.items():
            path = prefix + ROUTES[key]
            canonical = ORIGIN + path
            urls.append(canonical)
            schema = {
                "@context": "https://schema.org", "@type": "WebApplication",
                "name": f"OpenDevOps: {page['tab']}", "url": canonical,
                "description": page["description"], "inLanguage": lang,
                "applicationCategory": "DeveloperApplication", "operatingSystem": "Any",
                "isAccessibleForFree": True, "offers": {"@type": "Offer", "price": "0", "priceCurrency": "USD"},
                "publisher": {"@type": "Organization", "@id": "https://opsmith.ru/#organization", "name": "OPSMITH"},
            }
            nav = "".join(
                f'<a data-tool="{k}" href="{prefix}{route}"'
                + (' aria-current="page"' if k == key else '')
                + f'>{escape(pages[k]["tab"])}</a>' for k, route in ROUTES.items()
            )
            target = out / path.lstrip("/")
            target.mkdir(parents=True, exist_ok=True)
            landing = dict(page)
            if key == "infra":
                landing["title"] = "OpenDevOps | Incident console" if en else "OpenDevOps | Расследование инцидентов"
                landing["description"] = ("Investigate logs locally, review changes and explore a simulated incident."
                                          if en else "Проверяйте журналы и изменения локально. Разберите учебный инцидент и соберите проект кластера.")
            html = template.substitute(
                **{k: escape(v) for k, v in landing.items()}, lang=lang, prefix=prefix,
                canonical=canonical, route=ROUTES[key], nav=nav, key=key,
                language="RU" if en else "EN", alternate=("/" if en else "/en/") + ROUTES[key],
                service=SERVICES[key], schema=json.dumps(schema, ensure_ascii=False),
                pages=json.dumps({k: {**v, "service": SERVICES[k]} for k,v in pages.items()}, ensure_ascii=False),
                noscript="Enable JavaScript and WebAssembly to run OpenDevOps." if en else "Для запуска OpenDevOps включите JavaScript и WebAssembly.",
            )
            (target / "index.html").write_text(html, encoding="utf-8")
    cli_template = Template((web / "cli.html").read_text(encoding="utf-8"))
    labels = {
        "ru": dict(heading="Терминал OpenDevOps", description="Безопасная диагностика файлов и снимков в браузере через Go WASM.", tools="Инструменты", attach="Добавить файлы", copy="Копировать", export="Скачать", clear="Очистить экран", reset="Сбросить сеанс", output="Вывод терминала", command="Команда", run="Выполнить", privacy="Данные остаются в текущей вкладке. Не загружайте пароли и токены. Реальные облачные операции и shell недоступны.", native="Скачать нативный CLI", noscript="Для CLI необходимы JavaScript и WebAssembly."),
        "en": dict(heading="OpenDevOps terminal", description="Safe browser-based diagnostics of local files and snapshots through Go WASM.", tools="Tools", attach="Attach files", copy="Copy", export="Download", clear="Clear screen", reset="Reset session", output="Terminal output", command="Command", run="Run", privacy="Data stays in this tab. Do not attach passwords or tokens. Live cloud operations and shell access are unavailable.", native="Download native CLI", noscript="CLI requires JavaScript and WebAssembly."),
    }
    for lang, values in labels.items():
        prefix = "en/" if lang == "en" else ""
        target = out / prefix / "cli"
        target.mkdir(parents=True, exist_ok=True)
        urls.append(ORIGIN + "/" + prefix + "cli/")
        (target / "index.html").write_text(cli_template.substitute(
            **{k: escape(v) for k,v in values.items()}, lang=lang, prefix=prefix,
            home="/" + prefix, alternate="/cli/" if lang == "en" else "/en/cli/",
            language="RU" if lang == "en" else "EN"), encoding="utf-8")
    (out / "robots.txt").write_text(f"User-agent: *\nAllow: /\nSitemap: {ORIGIN}/sitemap.xml\n")
    (out / f"{KEY}.txt").write_text(KEY)
    entries = "".join(f"<url><loc>{url}</loc></url>\n" for url in urls)
    (out / "sitemap.xml").write_text(
        '<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n'
        + entries + "</urlset>\n", encoding="utf-8")
