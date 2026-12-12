# Cold Call Assist

Cold Call Assist is an outbound calling workspace built with React, Go, PostgreSQL, and Telnyx. The caller dials in the browser, chooses when to start or stop recording and transcription, and gets a suggested next line as the transcript updates. Call history keeps the transcript, recording reference, script, recap, outcome, notes, and follow-up SMS status.

## Run locally

The React development server opens a practice workspace with simulated calls and texts. Live mode requires a signed-in account and the Telnyx setup below.

Use Go 1.24 or later and Node.js 22 LTS or 24 LTS.

1. Copy `.env.example` to `.env`. Set `SESSION_SECRET` to a long random value. The Go commands load the root `.env` from `backend` as well as from the repository root.
2. Run `docker compose up -d postgres`. The sample database URL uses the local Docker service on `127.0.0.1:55432`. For Neon, use the pooled connection URL at runtime and the direct URL for migrations.
3. In `backend`, run `go run ./cmd/api`. Development mode applies migrations automatically. For a deployed environment, run `go run ./cmd/migrate` before starting the API.
4. In `frontend`, run `npm ci` and `npm run dev`. Open [Cold Call Assist](http://localhost:5173).

Vite defaults to `http://localhost:8080/api/v1`. To change the API base, set `VITE_API_URL` in the frontend build environment or in `frontend/.env.local`. Match `FRONTEND_URL` to the exact origin of the browser client. In production, use HTTPS and deploy the API and web app on the same site so the session cookie works.

## Connect Telnyx

1. In Telnyx Mission Control, set up a voice-capable phone number, an Outbound Voice Profile covering your destinations, and a Voice API application assigned to that profile. Set `TELNYX_PHONE_NUMBER` to the caller ID in international format and `TELNYX_VOICE_APPLICATION_ID` to the application ID.
2. Configure a credential-based SIP Connection with **Park Outbound Calls** and API v2 webhooks. Create a Telephony Credential for it. Set `TELNYX_BROWSER_CONNECTION_ID` to the SIP Connection ID and `TELNYX_CREDENTIAL_ID` to the Telephony Credential ID. The Go API exchanges the credential ID for a browser token and authorizes the PSTN leg from the parked-call event. Use a dedicated browser connection for this application. [Telnyx parked outbound call setup](https://support-v2.telnyx.com/en/articles/4351104-sip-connection-settings)
3. Set the SIP Connection and Voice API application webhook URLs to the same public HTTPS endpoint at `/api/v1/telnyx/webhook`. To test locally, forward that endpoint to port 8080. Set `TELNYX_API_KEY` and `TELNYX_PUBLIC_KEY` in the Go environment. The webhook public key is the base64-encoded Ed25519 key from Mission Control. [Telnyx webhook documentation](https://developers.telnyx.com/docs/voice/programmable-voice/receiving-webhooks)
4. For SMS, assign the sender number to an enabled Messaging Profile, point the profile webhooks at the same endpoint, and set `TELNYX_MESSAGING_PROFILE_ID`. The app sends individual follow-ups and receives delivery events. [Telnyx messaging API](https://developers.telnyx.com/api-reference/messages/send-a-message)
5. Set `TELNYX_ALLOWED_EMAILS` to the comma-separated accounts permitted to use the shared number. Set `WORKSPACE_INVITE_CODE` to a private value of at least 16 characters. New registrations require this code when it is configured. Use accounts you control and keep the invite code and the Telnyx API key server-side.
6. Optionally set `TELNYX_ASSIST_MODEL` to an enabled Telnyx Inference model that supports JSON output. This sends recent transcript turns and the call objective to Telnyx Inference for live suggestions and sends a bounded transcript window for the after-call recap. The built-in playbook reacts to finalized utterances and keeps the latest prospect excerpt when no model is configured. [Telnyx inference documentation](https://developers.telnyx.com/public/llms/ai/inference.txt)

During a connected call, confirm permission and click **Start recording**. The API then starts dual-channel MP3 recording and English transcription on the PSTN leg. **Stop capture** stops recording and transcription while leaving the call connected. Audio lives in Telnyx storage. Playback links are refreshed through Telnyx after workspace authorization and depend on the recording still being retained by Telnyx. [Telnyx recording API](https://developers.telnyx.com/api-reference/call-commands/recording-start) · [Telnyx real-time transcription](https://support-v2.telnyx.com/en/articles/8292490-real-time-transcription)

## Checks

- In `backend`, run `go test ./...`. Set `TEST_DATABASE_URL` to a development PostgreSQL URL to include the call-flow integration test. It creates a temporary schema and uses a simulated Telnyx server.
- In `frontend`, run `npm test` and `npm run build`.
