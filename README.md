# Aghazjah SMS Gateway

Aghazjah SMS Gateway is a self-hosted service that connects an Android phone to a server so the phone's SIM can send and receive SMS through an authenticated HTTP API.

This deployment is based on the upstream **httpSMS** project. The product and deployment are being prepared under the **Aghazjah** identity. It is not yet configured or approved for production use.

## Components

| Component | Technology | Purpose |
| --- | --- | --- |
| `api/` | Go, Fiber, GORM | HTTP API, authentication, message processing and webhooks |
| `web/` | Nuxt, Vue, TypeScript, Vuetify | Administration and user interface |
| `android/` | Kotlin, Android SDK, Firebase Cloud Messaging | Receives server notifications and uses the phone's SIM for SMS |
| `tests/` | Go, Docker Compose | API and end-to-end integration tests |

## How message delivery works

1. An authorized client submits an SMS request to the Aghazjah API.
2. The API queues the message and sends a Firebase Cloud Messaging (FCM) notification to the registered Android phone.
3. The Android app retrieves the queued message and sends it through the selected SIM.
4. The app reports the result to the API.
5. Incoming SMS messages can be forwarded to an authorized webhook.

The phone, SIM card, mobile network and Android permissions are required for SMS delivery. FCM only wakes/notifies the Android app; it is not the SMS carrier.

## Deployment status

- The upstream source and Git history are preserved in this repository.
- Product-facing web and Android labels are being prepared for Aghazjah.
- Firebase, domains, email, server deployment and production settings still require operator-owned configuration.
- CI currently validates API integration tests and the web application. It does not deploy services or publish an APK.
- No production server or release APK is declared ready.

## Local development

### Prerequisites

- Git
- Docker Engine and Docker Compose
- Go version compatible with `api/go.mod` and `tests/go.mod`
- Node.js and pnpm versions compatible with `web/package.json`
- Android Studio and Android SDK for Android development

### Start API and Web locally

1. Create local environment files:

   ```bash
   cp api/.env.docker api/.env
   cp web/.env.docker web/.env
   ```

2. Review the values. Use only Firebase credentials and service accounts owned by the operator. Never commit real credentials.
3. Start the stack:

   ```bash
   docker compose up --build
   ```

Default local endpoints:

- Web: `http://localhost:3000`
- API: `http://localhost:8000`

### Firebase and Android setup

FCM is required to notify the Android app when the API has an outgoing message.

1. Create a Firebase project controlled by Aghazjah.
2. Enable Firebase Cloud Messaging and the authentication methods required by the deployment.
3. Register an Android application using the current package ID `com.httpsms`. This package ID is intentionally retained for compatibility; changing it requires a separate migration and Firebase re-registration.
4. Download the matching `google-services.json` and place it at `android/app/google-services.json`. This real file is ignored by Git.
5. Configure matching Firebase Web SDK values in `web/.env` and the Firebase service-account credentials in `api/.env`.
6. Build a local debug APK:

   ```bash
   cd android
   ./gradlew assembleDebug
   ```

The output is normally `android/app/build/outputs/apk/debug/app-debug.apk`.

Never use Firebase credentials belonging to the upstream project or another operator.

### Planned APK delivery workflow

The intended build and installation process is:

1. GitHub Actions builds a debug APK from the approved Aghazjah branch.
2. Actions publishes the APK as a short-lived workflow artifact for testing.
3. The operator downloads and installs it on the designated Android phone, then verifies registration, FCM, SIM selection, sending and receiving.
4. After the real Firebase configuration and tests are stable, a separate signed release build is produced using an Aghazjah-owned Android signing key stored only in GitHub Secrets.
5. Release APKs are published as versioned GitHub Releases. Signing keys and Firebase credentials are never committed.

The Android artifact workflow is planned but is not yet enabled. The current CI does not build or distribute APKs.

### API system user

The API's asynchronous event processing requires a system user. Configure `EVENTS_QUEUE_USER_ID` and `EVENTS_QUEUE_USER_API_KEY` in `api/.env`, create the matching user record in the database, and restart the API. Generate unique credentials for this deployment.

## Tests

The integration suite uses disposable Docker services. See [tests/README.md](tests/README.md) for prerequisites, test data, setup and teardown.

The CI workflow runs API integration tests and validates the web application. It is validation-only and does not deploy the API, web app or Android APK.

## Security and operations

- Keep real `.env` files, Firebase service-account JSON, Android `google-services.json`, signing keys and API keys out of Git.
- Replace all example credentials and endpoints before deployment.
- Use HTTPS for public endpoints and restrict API access with unique credentials.
- Restrict who can create API keys and access SMS content.
- Review database backups, retention, rate limits, webhook authentication and logs before production use.
- Do not expose the Android phone's SMS permissions or API keys to untrusted users.

## Attribution and license

**Product/deployment identity:** Aghazjah  
**Local maintainer:** Saber Gohardehi

This repository is based on [NdoleStudio/httpsms](https://github.com/NdoleStudio/httpsms). The upstream project and its contributors retain their original authorship and copyright. The upstream source history and required notices are preserved. Local modifications are maintained separately and must not be represented as original upstream work.

This project is distributed under the **GNU Affero General Public License v3.0 (AGPL-3.0)**. See [LICENSE](LICENSE). Modifications and network use must comply with the license, including applicable source-availability requirements.
