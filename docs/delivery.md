# Set up CI/CD and promote an application image

**3.1.0 native guide.** Check the [mode matrix](features.md) before using these commands. The [private broker](operations.md) exposes a bounded subset.


[Knowledge base](README.md) · [База знаний](README.ru.md) · [Русский](delivery.ru.md) · [Deploy an application](platform.md) · [GitOps checks](infrastructure.md#inspect-a-gitops-resource)

Use **`delivery`** to turn a local Git commit into a directory of files for review. Use **`rollout`** to change one container image in an existing Kubernetes Deployment. If GitOps already manages the Deployment, promote the image in Git: a controller can overwrite a direct patch.

Both commands **preview offline by default**. Add `--json` for structured output. With `--run`, type `yes` to allow reads, review the result, then enter **`approve ID`** exactly as displayed within five minutes. Use the fresh ID for that review. `yes` alone authorizes no export or patch, and `--json` does not bypass confirmation.

In `opendevops chat --provider offline`, enter `Set up CI/CD` or `Настрой CI/CD` for export, or `Update deployment image` or `Обнови образ приложения` for rollout. Answer the local prompts. Approving rollout reads still contacts Kubernetes.

## 1. Preview and export a review bundle

Replace the example paths, repository, application settings and sample digests. In PowerShell, use absolute Windows paths and put each command on one line without `\`.

```sh
opendevops delivery --repo /work/repo --output /work/repo-review \
  --base main --remote https://github.com/org/repo.git \
  --name orders --namespace staging \
  --image registry.example.org/team/orders@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa \
  --port 8080 --replicas 2 --ci github --format manifests --gitops argocd
```

- `--repo` is the root of a local Git checkout. `--base` names an existing local branch, not `HEAD` or a commit expression. Commit the intended changes on that branch first. `--remote` supplies the GitOps source: a public `https://github.com/org/repo.git` or `https://gitlab.com/group/repo.git` URL without credentials. Verify the remote and branch yourself.
- `--output` must be a **new absolute local directory outside the checkout**. Its parent must already exist. Even an empty existing destination is rejected.
- Use a 1–24 character lowercase DNS name starting with a letter (`kubernetes` is reserved), an application namespace without the `kube-` prefix, a TCP port from 1 to 65535 and 1–100 replicas. For every image use `registry.example.org/path@sha256:HEX`, where `HEX` is 64 lowercase hexadecimal characters. Tags, credentials and registry ports are unsupported.
- Choose `--ci github` or `gitlab`, `--format manifests` or `helm`, and `--gitops argocd` or `flux`. For example, switch to `--remote https://gitlab.com/group/repo.git --ci gitlab --format helm --gitops flux` for GitLab and a Flux-managed chart.

The preview cannot detect the runtime or verify a digest. Repeat with `--run` and answer `yes`. [Hardened local Git inspection](../internal/source/delivery_project.go) pins the branch commit and reads only Git metadata and the tree listing. It does not read source or dependency file contents, check out files, run hooks, execute project code or fetch the remote. Uncommitted edits are excluded.

Use a SHA-1 Git worktree with regular files and simple paths. Symlinks, submodules, `Dockerfile.dockerignore` overrides and ambiguous project layouts are rejected. The detector expects one project at the root:

| Runtime | Committed files | Generated build assumptions |
|---|---|---|
| Go | `go.mod` and either `main.go` or `cmd/<name>/main.go` | One command matching `--name` if under `cmd/`; CGO disabled, final image `scratch` |
| Node.js | `package.json` and `package-lock.json` | Production dependencies via `npm ci` without install scripts; `npm start` |
| Python | `requirements.txt` and `main.py` | Binary wheels only; `python main.py` |

Check the commit, runtime, entry point, destination and **every generated file** before approval. Detection by filename cannot validate the build or the start command.

After approval, [export](../internal/change/delivery.go) rechecks the source and writes only the reviewed bundle. It does not edit the checkout, commit, push, build, publish an image, activate CI or contact a cluster. If the branch moved, review again. If export stopped partway, inspect the partial directory and retry with a new path; files are never overwritten or automatically removed.

## 2. Review the build and run CI manually

1. Compare the `Dockerfile` with the project's build and startup instructions. Check the pinned base images, dependency versions, entry point and port. `.dockerignore` starts by excluding everything. Check that the allowlist includes required assets and excludes credentials and `.env` files. Test the image as UID/GID `10001` with all capabilities dropped. The app must listen on the pod interface at the selected port.
2. Copy the reviewed build files, CI configuration and `deploy/` to a review branch, preserving hidden files. Reconcile existing files through a pull or merge request into the protected `--base` branch. CI needs `deploy/` to render the workload. Start with a known-good digest in `--image` and keep the new controller inactive until promotion. Never merge a sample digest into a watched path.
3. Configure a protected `registry` environment restricted to the trusted branch and authorized reviewers. Scope `REGISTRY_USERNAME` and `REGISTRY_PASSWORD` to that environment only. Give the publisher access to the repository named by `--image` before the `@`. Keep credentials out of Git, CLI arguments and chat.

The [generated pipelines](../internal/source/delivery_ci.go) run manually on the protected base branch. They build a Docker image, run `go test`, `npm test` or Python `unittest` discovery, and render `deploy/`. Check the logs for the expected tests. **Publishing is separate from deploying.**

| Provider | Start a build | Publish the tested image |
|---|---|---|
| GitHub Actions | Put `.github/workflows/delivery.yml` on the default branch. Open **Actions → Delivery → Run workflow**, select the protected base branch and leave `publish` off for a build-only run. | Start a run with `publish` enabled. Require review of the `registry` environment before the publish job runs. |
| GitLab CI | Use `.gitlab-ci.yml` and an isolated protected runner supporting rootless Docker-in-Docker with a per-job `/certs/client` volume. Choose **Build → Pipelines → New pipeline** on the protected base branch. | Mask and protect the environment variables and disable pipeline variable overrides. After build success, start the manual `publish` job before the candidate artifact expires in one day. |

The publish job loads `candidate/image.tar` from that build, pushes the image tagged with the commit SHA and records the registry's returned digest in `image-digest.txt`. Download that artifact and verify the source commit and image repository. Use its **full `repository@sha256:…` reference**, not the commit tag, a local image ID or the original `--image` value. CI does not update Git or deploy the image.

## 3. Promote through Git and activate one controller

In a new promotion pull or merge request, set the verified image in the [generated workload](../internal/source/delivery_manifests.go). Render from the repository root and inspect the Deployment and internal `ClusterIP` Service.

| Format | Where to promote the digest | Local review |
|---|---|---|
| `manifests` (Kustomize) | `deploy/deployment.json`, named container's `image` | `kubectl kustomize deploy` |
| `helm` | `deploy/values.yaml`, `image` alongside `replicas` | `helm lint deploy` then `helm template orders deploy --namespace staging` |

Merge the reviewed `deploy/` into `--base` at `--remote`. Keep `gitops/` separate from the workload. Prepare the target namespace, image pull access, controller and CRDs, repository access and deployment permissions. Check the destination cluster and namespace before applying controller resources yourself. **These activation steps are live changes outside OpenDevOps.**

- **Argo CD:** review `gitops/application.json` (`argocd` namespace, `default` project, in-cluster destination). Apply it to the controller cluster. Check the resolved branch revision and diff in Argo CD, then choose **Sync**. Automatic sync is off.
- **Flux:** apply `gitops/gitrepository.json` and either `gitops/kustomization.json` for manifests or `gitops/helmrelease.json` for Helm in `flux-system`. Both resources start suspended. Resume the source with `flux resume source git orders -n flux-system`, check the fetched revision, then run `flux resume kustomization orders -n flux-system` or `flux resume helmrelease orders -n flux-system` on that same cluster. Flux now reconciles subsequent branch changes. The generated Kustomization has pruning disabled.

Check the controller revision and health, Deployment readiness and a real application request. The generated TCP readiness probe only checks that the port accepts connections. For later releases, promote the **same tested digest** through each environment's reviewed configuration. For GitOps recovery, revert the digest in Git, merge and sync or reconcile again.

## 4. Roll out one image directly

For a Deployment you manage directly, install `kubectl` and supply a trusted absolute kubeconfig path and explicit HTTPS context with TLS verification. Allow API discovery, `get` on the selected Namespace and `get`/`patch` on the named `deployments.apps` resource. Use two distinct full image references; `--from` must exactly match the live pod template.

```sh
opendevops rollout --kubeconfig /work/kubeconfig --context lab \
  --namespace staging --name orders --container orders \
  --from registry.example.org/team/orders@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa \
  --to registry.example.org/team/orders@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
```

Repeat with `--run`, type `yes` and check the target and both images. The Deployment must already be ready: the controller has observed the current generation, all desired replicas are updated, ready and available, and none are unavailable. Paused, deleting or scaled-to-zero Deployments and init containers are unsupported.

After `approve ID`, the [conditional JSON patch](../internal/source/rollout.go) tests the UID, `resourceVersion`, container name and current image on the server before replacing just that image. It does not change Git. OpenDevOps waits up to **two minutes** for readiness. `Progressing=False` with `ProgressDeadlineExceeded` or `ReplicaFailure=True` for the observed generation can fail the rollout sooner.

### Verify or recover

- **Confirmed patch, then timeout or failed condition:** the approval includes one [conditional recovery attempt](../internal/change/rollout.go). OpenDevOps rechecks readiness and restores `--from` only if still unhealthy, with the same UID, expected post-patch generation, unchanged hash of the rest of the spec and `--to` still present. The reverse patch tests the current `resourceVersion` again. Recovery waits up to another two minutes for readiness. `verified` means the new revision is ready; `rolled_back` means the previous image is ready but the requested rollout failed.
- **Ambiguous write, interruption or drift:** there is no automatic undo for an unconfirmed patch. For `write_uncertain`, `verify_failed`, `rollback_skipped` or `rollback_uncertain`, inspect the actual object before retrying. Compare the UID, generation, images, replica counts and conditions with the review. Check events and coordinate with any other writer. If the Deployment is unhealthy, resolve it with the cluster operator first; a fresh `rollout` requires a ready baseline.

```sh
kubectl --kubeconfig /work/kubeconfig --context lab -n staging get deployment orders -o yaml
kubectl --kubeconfig /work/kubeconfig --context lab -n staging rollout status deployment/orders --timeout=2m
```

For a later reversal of a healthy direct rollout, preview again with the live digest as `--from` and the known-good digest as `--to`, then approve a new review. An image rollback does not reverse database migrations or external side effects.
