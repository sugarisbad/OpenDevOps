package source

import (
	"errors"
	"strings"
)

// DeliveryCI builds on a manual run and hands the exact image to a separate
// publication job. Only that job needs the protected registry environment.
func DeliveryCI(s DeliverySpec, p DeliveryProject) (map[string]string, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}

	// Use the runtime and source allowlist from the generated Dockerfile and
	// .dockerignore. The final Go image is scratch, so test its build stage.
	var test string
	switch p.Runtime {
	case "go":
		test = `docker build --target build --tag delivery:go-tests .
docker run --rm -e CGO_ENABLED=0 -e GOTOOLCHAIN=local delivery:go-tests go test -mod=readonly ./...`
	case "node":
		test = `docker run --rm -e NODE_ENV=test delivery:tested sh -ec 'cp -R . /tmp/test && cd /tmp/test && npm ci --include=dev --ignore-scripts --no-audit --no-fund && npm test'`
	case "python":
		test = `docker run --rm delivery:tested python -m unittest discover`
	default:
		return nil, errors.New("unsupported delivery CI runtime")
	}

	render := "kubectl kustomize /deploy > /dev/null"
	if s.Format == "helm" {
		render = "helm lint /deploy && helm template review /deploy > /dev/null"
	}
	build := `set -eu
docker build --tag delivery:tested .
` + test + `
docker build --network=none --file - deploy <<'RENDER'
FROM alpine/k8s:1.36.8@sha256:b8b23ddaa464e75889d71fcd8581d19bcad4d0b84d42ee7532afe2806031c034
COPY . /deploy
RUN ` + render + `
RENDER
mkdir candidate
docker save --output candidate/image.tar delivery:tested`

	path, workflow, indent := ".github/workflows/delivery.yml", deliveryGitHubCI, "          "
	if s.CI == "gitlab" {
		path, workflow, indent = ".gitlab-ci.yml", deliveryGitLabCI, "      "
	}
	// Validated branch and repository names appear only in CI metadata.
	repository, _, _ := strings.Cut(s.Image, "@")
	workflow = strings.NewReplacer(
		"__BASE__", s.Base,
		"__REPOSITORY__", repository,
		"__BUILD__", strings.ReplaceAll(build, "\n", "\n"+indent),
		"__PUBLISH__", strings.ReplaceAll(deliveryPublish, "\n", "\n"+indent),
	).Replace(workflow)
	return map[string]string{path: workflow}, nil
}

// Use the manifest digest returned by this push, not the local image ID or
// a subsequent lookup of a mutable tag. Require exactly one SHA-256 digest.
const deliveryPublish = `set -euo pipefail
docker load --input candidate/image.tar
target="$IMAGE_REPOSITORY:$COMMIT_SHA"
docker tag delivery:tested "$target"
DOCKER_CONFIG=$(mktemp -d)
export DOCKER_CONFIG
trap 'rm -rf "$DOCKER_CONFIG"' EXIT
printf '%s\n' "$REGISTRY_PASSWORD" | docker login "${IMAGE_REPOSITORY%%/*}" --username "$REGISTRY_USERNAME" --password-stdin
unset REGISTRY_PASSWORD REGISTRY_USERNAME
digest=$(docker push "$target" | awk -v tag="$COMMIT_SHA:" '$1 == tag && $2 == "digest:" {print $3}')
test "${#digest}" -eq 71
printf '%s\n' "$digest" | grep -Eq '^sha256:[0-9a-f]{64}$'
printf '%s@%s\n' "$IMAGE_REPOSITORY" "$digest" | tee image-digest.txt`

const deliveryGitHubCI = `name: Delivery
"on":
  workflow_dispatch:
    inputs:
      publish:
        description: Publish the tested image for reviewed promotion
        type: boolean
        default: false

permissions:
  contents: read

jobs:
  build:
    if: github.ref_protected && github.ref == 'refs/heads/__BASE__'
    runs-on: ubuntu-24.04
    timeout-minutes: 30
    steps:
      # Actions expression comparisons ignore case; Git refs do not.
      - name: Require the exact trusted branch
        env:
          TRUSTED_REF: 'refs/heads/__BASE__'
        run: test "$GITHUB_REF" = "$TRUSTED_REF"
      - uses: actions/checkout@d23441a48e516b6c34aea4fa41551a30e30af803 # v6.1.0
        with:
          persist-credentials: false
      - name: Build, test and render deploy/
        run: |
          __BUILD__
      - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
        if: inputs.publish
        with:
          name: candidate
          path: candidate/image.tar
          if-no-files-found: error
          retention-days: 1

  publish:
    needs: build
    if: inputs.publish
    runs-on: ubuntu-24.04
    timeout-minutes: 15
    # Restrict this environment to the protected branch and require review.
    environment: registry
    steps:
      - uses: actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333 # v8.0.2
        with:
          name: candidate
          path: candidate
      - name: Publish by commit and record the registry digest
        env:
          IMAGE_REPOSITORY: '__REPOSITORY__'
          COMMIT_SHA: ${{ github.sha }}
          REGISTRY_USERNAME: ${{ secrets.REGISTRY_USERNAME }}
          REGISTRY_PASSWORD: ${{ secrets.REGISTRY_PASSWORD }}
        run: |
          __PUBLISH__
      - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
        with:
          name: image-digest
          path: image-digest.txt
          if-no-files-found: error
`

const deliveryGitLabCI = `workflow:
  rules:
    - if: '$CI_PIPELINE_SOURCE == "web" && $CI_COMMIT_BRANCH == "__BASE__" && $CI_COMMIT_REF_PROTECTED == "true"'
    - when: never

# Use isolated protected runners with rootless DinD and a per-job /certs/client volume.
default:
  image: docker:29-cli@sha256:7033d6e9290fd5ef08d3844decb87257ec87670a62865d5be57f8fa10bbb3a08
  services:
    - name: docker:29-dind-rootless@sha256:050be9f76fef6484506bdafa3ff56fe4632d37dbc0c6ae961cf85be06a89da1a
      alias: docker

variables:
  DOCKER_HOST: tcp://docker:2376
  DOCKER_TLS_CERTDIR: /certs
  DOCKER_CERT_PATH: /certs/client
  DOCKER_TLS_VERIFY: "1"

stages: [build, publish]

build:
  stage: build
  timeout: 30m
  script:
    - |
      __BUILD__
  artifacts:
    access: maintainer
    expire_in: 1 day
    paths: [candidate/image.tar]

# Scope protected, masked REGISTRY_USERNAME and REGISTRY_PASSWORD variables
# to the protected registry environment only. Disable pipeline variable overrides.
publish:
  stage: publish
  needs: [build]
  when: manual
  allow_failure: false
  timeout: 15m
  environment:
    name: registry
    action: prepare
  variables:
    GIT_STRATEGY: empty
    IMAGE_REPOSITORY: '__REPOSITORY__'
    COMMIT_SHA: $CI_COMMIT_SHA
  script:
    - |
      __PUBLISH__
  artifacts:
    paths: [image-digest.txt]
`
