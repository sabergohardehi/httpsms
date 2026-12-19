# Repository instructions

This repository is a privately maintained self-hosted deployment based on the upstream httpSMS project. Preserve upstream copyright and license notices. Clearly identify local modifications; never claim upstream code as original work.

## Monorepo

- `api/`: Go 1.27 module using Fiber v3, GORM, CockroachDB/PostgreSQL-compatible storage, MongoDB, Redis, Firebase Cloud Messaging and event-driven services.
- `web/`: Nuxt 4, Vue 3, TypeScript, Vuetify 4, Pinia and pnpm.
- `android/`: Native Kotlin Android application. It uses Firebase Cloud Messaging to receive wake-up notifications and Android SMS APIs to send/receive messages through the phone's SIM.
- `tests/`: Go integration and end-to-end tests, Docker Compose dependencies, WireMock and a URL-backed phone-gateway emulator.

## Working rules

1. Read the relevant source, tests, configuration and existing documentation before changing behavior.
2. Keep changes scoped. Do not perform broad dependency upgrades or rename module/package identifiers without a dedicated issue.
3. Never commit secrets, real API keys, Firebase service-account files, Android `google-services.json`, signing keys or production environment files.
4. Do not restore upstream production endpoints, cloud project IDs, billing links, affiliate scripts, telemetry DSNs or deployment credentials.
5. The CI workflow is validation-only. Do not add deployment steps or connect this repository to upstream production services without a separate approved task.
6. Keep the existing AGPL-3.0 license and all required upstream attribution. Record local changes under the local maintainer's name without overwriting original authorship.
7. Do not change database schemas or migrations without reviewing compatibility and backup implications.
8. Add or update tests for behavior changes. Explain any tests that cannot be run.

## Useful commands

### API

```bash
cd api
go test ./...
go test -race ./pkg/services ./pkg/middlewares ./pkg/di -run TestRateLimit -count=1
```

Some integration tests require the disposable test stack described in `tests/README.md`.

### Web

```bash
cd web
pnpm install
pnpm lint
pnpm test
pnpm run generate
```

### Android

```bash
cd android
./gradlew test
./gradlew assembleDebug
```

An operator-owned Firebase project and `android/app/google-services.json` are required for a working FCM build. Do not substitute upstream credentials.

### Integration tests

```bash
cd tests
bash generate-firebase-credentials.sh firebase-credentials.json
bash generate-adapter-certificates.sh certs
export FIREBASE_CREDENTIALS=$(jq -c . firebase-credentials.json)
docker compose up -d --build --wait
docker compose wait seed
sleep 2
go test -v -timeout 300s ./...
docker compose down -v
```

## Architecture notes

- API request flow generally follows handlers, services and repositories. Preserve dependency injection and context propagation.
- Events use CloudEvents; local/test event processing is configured through environment variables.
- Web API and Firebase configuration is read from Nuxt runtime configuration and environment variables. Keep local defaults safe and neutral.
- Android receives FCM messages, fetches the queued message from the configured API, sends SMS through Android's telephony APIs and reports delivery state.
- The API module path currently reflects the upstream module. Do not change it until all imports, generated clients, build scripts and external dependencies have been assessed.

## Pull requests

Use focused branches and PRs. Include purpose, scope, risks, test results and any required operator configuration. Do not merge or deploy without explicit approval.
