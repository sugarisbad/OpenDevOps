# OpenDevOps 3.1.0 browser app

The public dashboard is offline WASM. It has no account endpoint, direct cloud access or execution runner. The [private preview](../docs/operations.md) is a separate installation. The walkthrough makes synthetic approvals only.

The static application at https://app.opsmith.ru/ uses the Go analysis and project
rendering packages in a dedicated Web Worker. `/en/` selects English (`#en` is
still supported for existing links). `scripts/web_pages.py` renders each tool
in both languages, its metadata, sitemap, robots.txt and IndexNow key. No server API,
cloud login, persistent browser storage or telemetry SDK is required. The host and
CDN receive requests for static resources. Files, form values and generated archives
stay in the browser; downloaded files are saved by the user.

## Build and preview

From the repository root with Go and Python 3 installed:

```sh
python scripts/build_web.py
python -m http.server 41873 --bind 127.0.0.1 --directory dist/web
```

Open `http://127.0.0.1:41873/`. The build uses the same Go SDK for `engine.wasm`
and `wasm_exec.js`. Set `GO` to the Go executable path if it isn't on PATH.
The build also runs the native CLI in offline preview mode to produce `examples.json`.
Each entry includes public sample inputs and a SHA-256 digest of the rendered file
map (or Yandex steps and estimate), serialized by Python with `sort_keys=True`.
On Linux, `python3 scripts/web_examples.py /path/to/opendevops` reproduces the
manifest. Compare the parsed JSON with the release before switching `site/current`.
Keep the native binary and verification script outside the document root.
Deploy only the generated static files in `dist/web/`. Do not serve the checkout.
Use `application/wasm` for the binary and gzip encoding for its compressed variant.
The sample Nginx configuration expects a read-only `/site/current` directory and
the app certificate and key in `/tls/`.

The Almaty host keeps the CLI, `web_examples.py` and `verify_web_release.sh`
in `/opt/opsmith-app/tools/current`, separate from `site/current`. Run
`/opt/opsmith-app/tools/current/verify_web_release.sh` as the deployment user
to check Nginx, the compressed bundle and all 12 offline previews. Pass a staged
site directory and tools directory as arguments to check a candidate release.
The verifier runs the CLI as `nobody` with an empty environment and no cloud
configuration. Use a CLI built from the same commit as the web bundle.

## Release checks

- Generate a managed and a K3s archive using the example inputs in `docs/infra.md`
  for each supported Terraform provider. Check `main.tf` and `.gitignore`, plus
  `bootstrap.yml` for K3s. No apply step runs in the browser. For Yandex Cloud,
  compare both modes with `opendevops provision --json` (steps and estimate).
  Local SSH paths are only needed by the CLI and never appear in the web export.
- Check the GitHub Actions, Kubernetes/Helm and Terraform examples. A failed
  CI job must produce a report, not a worker error. Test a malformed file and
  use Reset before loading a new input.
- After the engine loads, disconnect the network and verify file analysis,
  export and switching tools. A worker restart after cancellation or an error
  may require a new download.
- Check both locales and narrow windows. When upgrading the engine, update the
  release and manual links in `app.js` and `index.html` together.

## Icons

The local SVGs use [SVG Logos](https://github.com/gilbarbara/logos) (AWS,
Google Cloud, Azure, Kubernetes) and [Simple Icons](https://simpleicons.org/)
(K3s, VK), via Iconify, CC0. The Selectel and Yandex Cloud icons come from
[Selectel](https://selectel.ru/favicon.svg) and
[Yandex Cloud](https://storage.yandexcloud.net/cloud-www-assets/main-icons/favicon/favicon.svg).

## Browser CLI (WASM)

Open /cli/ (Russian) or /en/cli/ (English). The dedicated terminal lazily creates
the existing worker when the first command runs. Type help or demo ci.
Attach local files through the picker, then use their aliases (f1, f2, etc.).
For example: ci f1, terraform f1 f2, diagnose f1, cluster demo f1 f2 f3.
The diagnose command runs deterministic pattern matching on text, including
YAML/logs, not a YAML schema validator. The review command accepts unified diffs.
History and attachments are memory-only; Reset clears the session and terminates
the worker. Reports may contain sensitive evidence: sanitize input and review
outputs before copying or downloading. The browser has no shell, native access
or live cloud credentials; use the native CLI for live operations.
