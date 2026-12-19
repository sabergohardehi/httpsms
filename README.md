# httpSMS — Self-hosted SMS Gateway

This repository contains a privately maintained, self-hosted deployment of **httpSMS**. It connects an Android phone to a server so the phone's SIM can send and receive SMS through an HTTP API.

The current goal is to operate the service under our own infrastructure and later integrate it with MenuMania as an additional SMS channel. It is not yet configured for production use.

## Project components

| Component | Technology | Purpose |
| --- | --- | --- |
| `api/` | Go, Fiber, GORM | HTTP API, authentication, message processing and webhooks |
| `web/` | Nuxt, Vue, TypeScript, Vuetify | Administration and user interface |
| `android/` | Kotlin, Android SDK, Firebase Cloud Messaging | Receives server notifications and uses the phone's SIM for SMS |
| `tests/` | Go, Docker Compose | API and end-to-end integration tests |

## Message flow

1. A trusted client sends a request to the API.
2. The API queues the outgoing message and notifies the registered Android phone through Firebase Cloud Messaging (FCM).
3. The Android app retrieves the message and sends it through the selected SIM.
4. The app reports the result to the API.
5. Incoming SMS messages can be forwarded to a configured webhook.

The Android phone, SIM card, network connectivity and Android permissions are required for SMS delivery. FCM is used for device notification; it is not the SMS carrier.

## Repository status

- The upstream source and Git history have been copied into this private repository.
- Self-hosted Firebase, domain, email, deployment and production settings still need to be configured.
- The CI workflow validates code and tests only. It does not deploy to any external service.
- No production APK or server deployment is currently declared ready.

## Local development

### Prerequisites

- Git
- Docker Engine and Docker Compose
- Go version compatible with `api/go.mod` and `tests/go.mod`
- Node.js and pnpm versions compatible with `web/package.json`
- Android Studio and the Android SDK for Android development

### Run the backend and web interface

1. Create local environment files from the provided examples:

   ```bash
   cp api/.env.docker api/.env
   cp web/.env.docker web/.env
   ```

2. Review the values in both files. Set your own Firebase service-account credentials, SMTP settings and other integrations where required. Do not commit real credentials.

3. Start the stack:

   ```bash
   docker compose up --build
   ```

The default local endpoints are:

- Web: `http://localhost:3000`
- API: `http://localhost:8000`

### Firebase and Android setup

FCM is required to wake the Android app when the API has an outgoing message.

1. Create and configure a Firebase project that you control.
2. Enable Firebase Cloud Messaging and the authentication methods required by your deployment.
3. Register an Android application using the package name `com.httpsms`.
4. Download that project's `google-services.json` and place it at `android/app/google-services.json`. This file is intentionally excluded from Git.
5. Configure the matching Firebase web settings in your local `web/.env` and the service-account credentials in `api/.env`.
6. Build the Android app from the `android/` directory:

   ```bash
   ./gradlew assembleDebug
   ```

Never use credentials belonging to the upstream service or another operator.

### System user

The API's asynchronous event processing requires a system user. Configure `EVENTS_QUEUE_USER_ID` and `EVENTS_QUEUE_USER_API_KEY` in `api/.env`, create the matching user record in the database, and restart the API. Use unique credentials generated for your own deployment.

## Tests

The integration suite runs against disposable services in Docker. See [tests/README.md](tests/README.md) for prerequisites, test data, setup and teardown commands.

The repository CI workflow runs the integration tests and validates the web application on pushes and pull requests targeting `main`. CI does not deploy the API, web app or Android APK.

## Configuration and security

- Keep real `.env` files, Firebase service-account JSON, Android `google-services.json`, signing keys and API keys out of Git.
- Replace all example credentials and endpoints before deployment.
- Use HTTPS for public endpoints and restrict API access with unique credentials.
- Do not expose the Android phone's SMS permissions or API keys to untrusted users.
- Review database backups, retention, rate limits and webhook authentication before production use.

## Maintenance and attribution

**Maintainer of this private deployment:** Saber Gohardehi.

This repository is based on [NdoleStudio/httpsms](https://github.com/NdoleStudio/httpsms). The upstream project and its contributors retain their original authorship and copyright. Changes made in this repository are maintained separately; upstream notices and the original commit history are preserved.

This project is distributed under the **GNU Affero General Public License v3.0 (AGPL-3.0)**. See [LICENSE](LICENSE) for the complete license text. Modifications and network use must comply with the license, including its applicable source-availability requirements.
