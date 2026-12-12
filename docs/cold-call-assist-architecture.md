# Cold Call Assist — MVP architecture and data schema

**Status:** proposed architecture  
**Scope:** product and data design only; this document intentionally does not prescribe implementation code.

## 1. Product definition

Cold Call Assist is a real-time companion for a salesperson during an outbound or inbound call. With the caller's explicit recording confirmation, it should:

1. capture the call audio through an approved telephony/audio source;
2. create a live, speaker-attributed transcript;
3. continuously generate short, actionable talk tracks using the call context and the caller's guidance;
4. retain an immutable call record, transcript, recording reference, and AI activity after the call;
5. classify the outcome (for example, hangup, denial, qualified, or callback) using system and user-defined categories;
6. calculate performance metrics over time; and
7. offer a call-specific chat where answers are grounded in that call's transcript and artifacts.

The product is an assistant, not an autonomous caller. It must not transmit audio, make decisions, or claim recording consent on the user's behalf.

## 2. MVP tenancy rule

For the MVP, each new user gets exactly one organization and is its administrator. This makes every record tenant-scoped from day one while avoiding invitations, seat management, and multi-organization switching.

| Event | Required write |
| --- | --- |
| User registration succeeds | Create a `users` record, an `organizations` record, and an `organization_memberships` record in one transaction. |
| Organization creation | Generate a stable ID and unique slug; assign the membership role `admin`. |
| Every tenant-owned record | Store `organization_id` and query it alongside the record ID. |
| Future multi-tenant upgrade | Add invitations/memberships and organization selection; do not change ownership columns or cross-tenant authorization rules. |

The current schema should use the role set `admin` (not `owner`) for this MVP rule, then add `owner` later if billing ownership or organization transfer needs a separate concept.

## 3. Critical consent and audio constraints

Recording and transcription rules vary by country/state and by the participants' locations. The product must obtain a positive, timestamped confirmation before recording begins and must provide a visible recording indicator and an immediate stop control. Product/legal review must decide whether the user must also deliver an audible consent statement to the other participant for each jurisdiction they call.

There is an important technical distinction:

- Browser microphone permission captures the **user's microphone**, not reliably the remote caller's audio.
- A full two-speaker recording normally requires an integrated telephony provider that can stream or record both call legs, or a supported desktop/mobile integration that explicitly exposes both audio tracks.
- The architecture should preserve separate `agent` and `prospect` tracks when available. This provides deterministic speaker attribution and is substantially more accurate than diarizing a mixed track.

Do not treat browser permission alone as sufficient consent to record the other party or as proof that their audio can be captured.

## 4. Architecture overview

```mermaid
flowchart LR
  A[Agent web app] -->|start call + consent confirmation| B[API]
  T[Telephony provider / desktop integration] -->|two audio tracks or mixed stream| C[Realtime media gateway]
  C --> D[Speech-to-text provider]
  D -->|partial and final segments| E[Transcript service]
  E --> B
  E --> F[Realtime assist engine]
  F -->|short script cards| A
  A -->|agent guidance prompt| F
  C --> G[Private object storage]
  B --> H[(Neon Postgres)]
  E --> H
  F --> H
  G --> H
  H --> I[Analytics worker]
  H --> J[Call chat retrieval + LLM]
  J --> A
```

### Components and responsibilities

| Component | Responsibility | Persistence |
| --- | --- | --- |
| Web app | Capture permission/consent, show live transcript and script cards, allow manual outcomes/categories, host per-call chat. | No durable source of truth. Local UI state only. |
| API | Auth, organization scoping, call lifecycle, authorization, signed upload/download URLs, data retrieval. | Neon/Postgres. |
| Telephony/media gateway | Receives provider webhooks and streams audio; normalizes timestamps/tracks; handles reconnects. | Ephemeral session state; raw recording goes to object storage. |
| Speech-to-text adapter | Sends audio to a selected real-time transcription provider and normalizes its events. | Emits transcript segments; provider identity is logged. |
| Transcript service | Orders, deduplicates, finalizes, and indexes transcript segments; marks speaker confidence. | Neon/Postgres. |
| Real-time assist engine | Builds a bounded context window, applies user/organization guidance, calls the LLM, and emits concise, attributable script cards. | Suggestions and source ranges in Neon/Postgres. |
| Object storage | Encrypted audio recordings and optional provider event payload archives. | GCS or equivalent; database holds only object keys/metadata. |
| Analytics worker | Computes metrics after a call and recomputes them when an outcome or category changes. | Neon/Postgres aggregates/cache. |
| Call chat service | Retrieves only the authorized call's transcript/artifacts, asks an LLM, and stores messages plus citations. | Neon/Postgres. |

## 5. Call lifecycle and real-time flow

```mermaid
stateDiagram-v2
  [*] --> Draft
  Draft --> AwaitingConsent: agent starts call session
  AwaitingConsent --> Recording: agent confirms consent
  AwaitingConsent --> NotRecorded: consent declined / unavailable
  Recording --> Live: media stream connected
  Live --> Reconnecting: stream interrupted
  Reconnecting --> Live: stream restored
  Reconnecting --> Completed: call ends
  Live --> Completed: call ends
  Completed --> Processing: finalize transcript and outcome signals
  Processing --> Ready: analytics and call summary complete
  NotRecorded --> Ready: save metadata only
  Ready --> [*]
```

1. The agent creates a `call` in `awaiting_consent` state and selects the organization prompt/profile that should guide the assistant.
2. The UI records the affirmative action in `recording_consents`. Only then may the media gateway request/accept recording audio.
3. The media source opens a provider-authenticated stream. Every packet is tagged with `call_id`, `track`, sequence number, and media timestamp.
4. The transcription adapter produces partial and final `transcript_segments`. Partial segments are UI-only/replaceable; final segments are durable.
5. The assist engine reacts to final segments and carefully selected partial text. It uses a short rolling window, the call objective, the prospect context, and the user-entered guidance prompt. It stores each emitted suggestion with source segment IDs.
6. On call completion, finalize the recording reference, transcript, provider duration, automatic outcome recommendation, and analytics facts. The agent can correct the outcome/category afterwards.
7. Call chat becomes available once final transcript segments exist. It returns answers with transcript citations, not unsupported claims.

### Latency budget for real-time assistance

Aim for a script card that is useful before the conversation moves on:

| Stage | Target |
| --- | --- |
| Media packet to partial transcription | under 700 ms |
| Final transcript segment after speech pause | under 1.5 s |
| Context assembly plus LLM generation | under 1.0 s |
| End-to-end final-segment to script card | under 2.5 s |

Use streaming/provider adapters and a small contextual prompt. Do not send the full call transcript to the LLM for every turn.

## 6. Speaker attribution model

Preferred order of accuracy:

1. **Separate media tracks:** map telephony leg/track directly to `agent` or `prospect`.
2. **Provider participant metadata:** map provider speaker IDs to the known agent/remote participant.
3. **Diarization fallback:** store `speaker_unknown` or an inferred speaker with a confidence score; allow an agent correction after the call.

Each transcript segment must record both `speaker_role` and `attribution_method`. Never present a low-confidence diarization result as certain in analytics or call chat.

## 7. Core data model

All IDs may be ULIDs/UUIDs, but use one ID format consistently. Every organization-owned table includes `organization_id`; each repository query must include it.

### Identity and tenancy

| Table | Key fields | Notes |
| --- | --- | --- |
| `users` | `id`, `email`, `name`, `password_hash`, timestamps | Existing application identity. |
| `organizations` | `id`, `slug`, `name`, `default_assist_prompt`, timestamps | One per user for MVP; contains organization-level defaults. |
| `organization_memberships` | `organization_id`, `user_id`, `role`, timestamps | Create exactly one `admin` membership on signup. |

### Calls, consent, and media

| Table | Key fields | Notes |
| --- | --- | --- |
| `calls` | `id`, `organization_id`, `agent_user_id`, `status`, `direction`, `started_at`, `ended_at`, `duration_seconds`, `outcome_category_id`, `outcome_source`, `assist_prompt_snapshot`, timestamps | The call is the aggregate root. Snapshot guidance so historical AI behavior remains explainable. |
| `recording_consents` | `id`, `call_id`, `confirmed_by_user_id`, `status`, `captured_at`, `method`, `jurisdiction_note`, `evidence_reference` | Immutable proof of the agent's affirmative confirmation; `granted`, `declined`, or `revoked`. |
| `recordings` | `id`, `call_id`, `storage_key`, `provider_recording_id`, `format`, `duration_ms`, `track_layout`, `encryption_key_version`, `retention_expires_at`, timestamps | Object key only; never store audio blobs in Postgres. One row per recording or track. |
| `call_participants` | `id`, `call_id`, `role`, `display_name`, `provider_participant_id`, `phone_number_hash`, timestamps | Store a normalized/hash form of phone number unless a legitimate product need requires plaintext. |
| `media_stream_events` | `id`, `call_id`, `event_type`, `sequence_number`, `occurred_at`, `payload_reference` | Optional operational audit for disconnects and provider events. Avoid raw sensitive payloads in normal logs. |

### Transcript and AI assistance

| Table | Key fields | Notes |
| --- | --- | --- |
| `transcript_segments` | `id`, `call_id`, `sequence_number`, `started_at_ms`, `ended_at_ms`, `text`, `is_final`, `speaker_role`, `attribution_method`, `speaker_confidence`, `transcription_provider`, timestamps | Unique on `(call_id, sequence_number, revision)`; partial text is replaced/finalized safely. |
| `transcript_segment_revisions` | `id`, `segment_id`, `text`, `is_final`, `provider_event_id`, `created_at` | Preserve corrections and provider revisions without overwriting evidence. |
| `assist_prompts` | `id`, `organization_id`, `created_by_user_id`, `name`, `instructions`, `is_default`, timestamps | Reusable guidance templates. The active text is also snapshotted to `calls`. |
| `assist_suggestions` | `id`, `call_id`, `trigger_segment_id`, `kind`, `content`, `status`, `model_provider`, `model_name`, `prompt_version`, `created_at`, `shown_at`, `dismissed_at`, `used_at` | `kind`: objection handling, discovery, next question, follow-up, compliance warning. Do not infer "used" merely because it was shown. |
| `assist_suggestion_sources` | `suggestion_id`, `transcript_segment_id` | Makes each suggestion explainable and debuggable. |

### Outcomes, categories, and analytics

| Table | Key fields | Notes |
| --- | --- | --- |
| `call_categories` | `id`, `organization_id`, `name`, `kind`, `color`, `is_system`, `is_active`, timestamps | Seed system categories: `hangup`, `denial`, `qualified`, `callback`, `voicemail`, `no_answer`, `other`. Permit custom categories. |
| `call_category_assignments` | `call_id`, `category_id`, `assigned_by_type`, `assigned_by_user_id`, `confidence`, `created_at` | Supports multi-label categorization; `calls.outcome_category_id` points to the primary category. |
| `call_metrics` | `call_id`, `talk_time_agent_ms`, `talk_time_prospect_ms`, `talk_listen_ratio`, `longest_agent_monologue_ms`, `interruption_count`, `question_count`, `objection_count`, `follow_up_commitment`, `computed_at`, `model_version` | Derived facts, never user-entered source data. Keep formula/model version. |
| `analytics_daily` | `organization_id`, `user_id`, `day`, `total_calls`, category counts, duration/talk-time sums, conversion counts, `computed_at` | A rebuildable aggregate for dashboards, not the sole source of truth. |

### Call-specific chat

| Table | Key fields | Notes |
| --- | --- | --- |
| `call_chat_threads` | `id`, `call_id`, `created_by_user_id`, timestamps | One default thread is enough for MVP; schema allows more later. |
| `call_chat_messages` | `id`, `thread_id`, `role`, `content`, `model_provider`, `model_name`, `prompt_version`, `created_at` | Roles: `user`, `assistant`, `system`. Keep system messages/version for audit, never expose secrets. |
| `call_chat_citations` | `message_id`, `transcript_segment_id`, `start_offset`, `end_offset` | The assistant must cite the exact transcript segment(s) used for factual statements. |

### Audit and operational records

| Table | Key fields | Notes |
| --- | --- | --- |
| `audit_log` | `id`, `organization_id`, `actor_user_id`, `action`, `resource_type`, `resource_id`, `metadata`, `created_at` | Track consent changes, recording deletion, category edits, prompts, and admin actions. |
| `webhook_events` | `provider`, `event_id`, `event_type`, `call_id`, `processed_at`, `status` | Idempotency key for telephony, transcription, and billing webhooks. |

## 8. Essential indexes and constraints

- `users.email` unique.
- `organizations.slug` unique.
- `organization_memberships (organization_id, user_id)` primary/unique; index `user_id`.
- `calls (organization_id, started_at DESC)` and `(agent_user_id, started_at DESC)`.
- `transcript_segments (call_id, sequence_number, revision)` unique; `(call_id, started_at_ms)` index.
- `recording_consents (call_id, captured_at DESC)` index.
- `assist_suggestions (call_id, created_at)` index.
- `call_categories (organization_id, name)` unique; system categories are seeded per organization or represented by a system catalog.
- `call_category_assignments (call_id, category_id)` unique.
- `call_chat_messages (thread_id, created_at)` index; `call_chat_citations.message_id` index.
- `analytics_daily (organization_id, user_id, day)` unique.
- Foreign keys with explicit delete behavior: cascade only for data that must disappear with a call/organization; retain or anonymize audit/consent records according to the retention policy.

## 9. Authorization rules

For the MVP, an authenticated user can access a record only when they have an `admin` membership in its `organization_id`. Every resource lookup must enforce organization scope in the data access layer, not merely in the HTTP handler.

| Resource | Rule |
| --- | --- |
| Call, transcript, recording, suggestions, chat, metrics | Membership in the call's organization. |
| Object storage download | API issues a short-lived signed URL only after the same call authorization check. |
| Provider webhook | Verify provider signature first; resolve organization only from a trusted call/provider mapping. |
| Analytics | Aggregate only calls belonging to the requested organization/user/time range. |

## 10. AI safety and grounding requirements

- Treat live scripts as suggestions, not facts. Clearly label them as AI-generated.
- Attach transcript-segment sources to each suggestion and citation rows to factual chat answers.
- Limit real-time context to the current call's recent final segments, selected metadata, and the active prompt. Do not cross-contaminate calls or organizations.
- Snapshot model provider, model name, prompt version, and timestamps for every suggestion/chat answer.
- Redact or minimize secrets and sensitive personal data before sending content to any external AI provider.
- Make retention controls apply consistently to audio, transcripts, generated suggestions, chat, and provider archives.
- Allow the user to flag/correct speaker attribution, transcript text, and call category; retain the original and correction history.

## 11. Suggested MVP screens

1. **Call console:** consent confirmation, recording status, live transcript, active script cards, guidance prompt input, stop/end call control.
2. **Call review:** recording playback (if retained), final transcript, category/outcome editor, metrics, suggestions history, and call chat.
3. **Performance dashboard:** call volume, outcome/category distribution, connects, talk/listen ratio, callback/qualified rates, and date filters.
4. **Category and prompt settings:** edit custom call categories and reusable assist prompts.

## 12. Architecture decisions to make before implementation

1. Which telephony source is the MVP using: a provider with dual-track media streaming, a browser calling SDK, or a desktop integration?
2. Which locations/jurisdictions will users call, and what consent statement/flow has legal approval?
3. Will recordings be retained by default, opt-in, or transcript-only after a retention period?
4. Which transcription provider supports the required latency, speaker handling, languages, and data-processing agreement?
5. Which LLM provider/model meets latency, cost, and privacy requirements for real-time suggestions and grounded call chat?
6. What is the initial outcome taxonomy and the precise definition of a successful call/conversion?
7. What data-retention and deletion windows apply to recordings, transcripts, chat, and analytics?

## 13. Recommended next design artifact

Before code, write a small API/event contract for the call lifecycle: `call.created`, `consent.granted`, `media.connected`, `transcript.partial`, `transcript.final`, `assist.suggestion.created`, `call.completed`, and `analytics.computed`. Define the required payload, idempotency key, tenant ID, and ordering behavior for each event. This will keep the web UI, media gateway, transcription adapter, and AI service loosely coupled.
