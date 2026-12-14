# Technical Roadmap

The current architecture is suitable for development and an MVP. This document tracks the work required before treating the service as production-ready.

## Priority 1: Message Reliability

- Replace the in-memory channel with a durable queue when moving beyond the MVP.
- Add retries with exponential backoff for temporary database, AI, and Meta API failures.
- Add dead-letter handling for messages that repeatedly fail.
- Track message processing state separately from webhook receipt state.
- Prevent the gap where a receipt is stored but the process exits before the message is queued.
- Define how to handle the ambiguous case where Meta accepts an outbound message but the HTTP response is lost.

### Completion criteria

- A process restart does not lose accepted messages.
- Failed work is retried and observable.
- Duplicate delivery does not create duplicate business effects.

## Priority 2: Conversation Ordering

In the single-process service, the customer's WhatsApp ID determines the FIFO
queue and worker. Each worker completes one message before starting the next.
Conversations and sessions remain scoped to the resolved tenant. The service
processes deliveries in queue insertion order.

- Preserve per-conversation ordering when introducing a durable queue or multiple instances.

### Completion criteria

- Messages from one conversation are processed in order.
- Different conversations can still be processed concurrently.

## Priority 3: Messaging Workflow

The Gemini intent preview uses the active chat session and replies on WhatsApp
with the selected label. The classifier can also be evaluated on synthetic
chats. Executing workflows by intent, creating tickets for human support, and
answering from weekly hours or service catalogs are still planned.

Tenant-owner endpoints manage the service catalog and custom service hours
with optimistic concurrency and reject overlapping intervals. Business-hours
storage is still planned.

The read-only tenant inbox exposes paginated conversations and message history
across chat sessions. The Next.js frontend in `web/` uses this inbox for
tenant owners and the existing tenant list for platform admins.

- Decide how interactive button and list replies should be processed.
- Do not report ignored message types as successfully processed.
- Add support for required media types such as images, audio, documents, and video.

### Completion criteria

- Every accepted message type has explicit processing behavior.
- Unsupported types are logged and measured clearly.
- AI generation remains separate from WhatsApp delivery.

## Priority 4: Security

Platform admins can manage all tenants. Tenant owners use `/v1/tenants/me` to
read and rename their own tenant. Both use bearer tokens and can retrieve their
current account and role through `/v1/accounts/me`.

- Rate-limit account sign-in attempts.
- Encrypt tenant access tokens or move them to a secrets manager.
- Define access-token rotation and revocation procedures.
- Avoid including credentials or message contents in operational logs.

### Completion criteria

- Public callers cannot create or inspect tenants without authorization.
- Access tokens are not stored as plaintext application data.

## Priority 5: WhatsApp Sender

- Parse successful Meta responses and retain the outbound WhatsApp message ID.
- Parse Meta error responses into a structured error type.
- Make the Graph API version configurable.
- Drain successful HTTP response bodies so connections can be reused.
- Handle Meta rate limits and retryable status codes.

### Completion criteria

- Outbound requests expose the Meta message ID and structured failures.
- Retry decisions can be made without parsing error strings.

## Priority 6: HTTP and Validation

- Make webhook error responses consistent.
- Add middleware for panic recovery, request IDs, and structured logging.
- Review webhook behavior for malformed signed events to avoid unnecessary retry loops.

## Priority 7: Database Operations

- Configure maximum open connections, idle connections, and connection lifetime.
- Add a retention policy for `received_inbound_messages`.
- Add integration tests that execute migrations and stores against MySQL.
- Review indexing as message and tenant volume grows.

## Priority 8: Tests and Observability

- Add worker-pool concurrency and shutdown tests.
- Add HTTP server lifecycle tests.
- Add an integration test covering webhook receipt through outbound Meta request.
- Add metrics for queue depth, processing duration, failures, retries, and duplicates.
- Add health and readiness endpoints for the HTTP server, database, and future queue.

## Current Temporary Decisions

- Each worker reads from a buffered in-memory Go channel.
- Processing failures are logged but not retried.
- Text messages receive an intent label when Gemini is configured and use echo mode otherwise. Interactive messages are currently ignored by the messaging processor.
- Receipt idempotency prevents repeated webhook handoff but does not guarantee successful processing.
- The service runs as a single process; ordering is local to its in-memory queues.
