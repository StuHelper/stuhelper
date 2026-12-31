-- name: CreateFeedbackTicket :one
INSERT INTO platform.feedback_tickets(
    ticket_no, source, dedupe_key, reporter_id, sender_email, external_message_id,
    auth_results, suspicious, category, subject, state, received_at
)
VALUES (
    sqlc.arg(ticket_no)::text,
    sqlc.arg(source)::text,
    nullif(sqlc.arg(dedupe_key)::text, ''),
    nullif(sqlc.arg(reporter_id)::text, '')::uuid,
    sqlc.arg(sender_email)::text,
    sqlc.arg(external_message_id)::text,
    sqlc.arg(auth_results)::text,
    sqlc.arg(suspicious)::boolean,
    sqlc.arg(category)::text,
    sqlc.arg(subject)::text,
    sqlc.arg(state)::text,
    coalesce(sqlc.narg(received_at)::timestamptz, now())
)
RETURNING id::text;

-- name: GetFeedbackTicketByDedupeKey :one
SELECT id::text FROM platform.feedback_tickets WHERE dedupe_key = sqlc.arg(dedupe_key)::text;

-- name: InsertFeedbackMessage :one
INSERT INTO platform.feedback_messages(ticket_id, direction, author_id, body, delivery_state, idempotency_key)
VALUES (
    sqlc.arg(ticket_id)::text::uuid,
    sqlc.arg(direction)::text,
    nullif(sqlc.arg(author_id)::text, '')::uuid,
    sqlc.arg(body)::text,
    sqlc.arg(delivery_state)::text,
    nullif(sqlc.arg(idempotency_key)::text, '')
)
RETURNING id::text AS id, ticket_id::text AS ticket_id, direction, coalesce(author_id::text,'')::text AS author_id, body, delivery_state, created_at;

-- name: GetFeedbackMessageByIdempotencyKey :one
SELECT id::text AS id, ticket_id::text AS ticket_id, direction, coalesce(author_id::text,'')::text AS author_id, body, delivery_state, created_at
FROM platform.feedback_messages
WHERE ticket_id = sqlc.arg(ticket_id)::text::uuid AND idempotency_key = sqlc.arg(idempotency_key)::text;

-- name: UpdateFeedbackMessageDelivery :exec
UPDATE platform.feedback_messages
SET delivery_state = sqlc.arg(delivery_state)::text
WHERE id = sqlc.arg(id)::text::uuid;

-- name: LockFeedbackAttachmentAsset :one
SELECT id::text AS id, filename, mime_type, size_bytes
FROM core.media_assets
WHERE id = sqlc.arg(id)::text::uuid
  AND owner_id = sqlc.arg(uid)::text::uuid
  AND purpose = 'feedback_attachment'
  AND state = 'staging'
FOR UPDATE;

-- name: ActivateFeedbackAttachmentAsset :exec
UPDATE core.media_assets
SET state = 'active', module = 'feedback', target_id = sqlc.arg(ticket_id)::text::uuid, updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND state = 'staging';

-- name: InsertFeedbackAttachment :one
INSERT INTO platform.feedback_attachments(ticket_id, message_id, media_asset_id, filename, mime_type, size_bytes, status)
VALUES (
    sqlc.arg(ticket_id)::text::uuid,
    sqlc.arg(message_id)::text::uuid,
    nullif(sqlc.arg(media_asset_id)::text, '')::uuid,
    sqlc.arg(filename)::text,
    sqlc.arg(mime_type)::text,
    sqlc.arg(size_bytes)::bigint,
    sqlc.arg(status)::text
)
RETURNING id::text AS id, ticket_id::text AS ticket_id, message_id::text AS message_id,
    coalesce(media_asset_id::text,'')::text AS media_asset_id, filename, mime_type, size_bytes, status, created_at;

-- name: ListMyFeedbackTickets :many
SELECT
    id::text AS id, ticket_no, source, category, subject, state, revision,
    received_at, closed_at, created_at, updated_at
FROM platform.feedback_tickets
WHERE reporter_id = sqlc.arg(uid)::text::uuid
  AND (sqlc.arg(last_id)::text = '' OR (created_at, id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: GetMyFeedbackTicket :one
SELECT
    id::text AS id, ticket_no, source, category, subject, state, revision,
    received_at, closed_at, created_at, updated_at
FROM platform.feedback_tickets
WHERE id = sqlc.arg(id)::text::uuid AND reporter_id = sqlc.arg(uid)::text::uuid;

-- name: ListAdminFeedbackTickets :many
SELECT
    t.id::text AS id, t.ticket_no, t.source,
    coalesce(t.reporter_id::text, '')::text AS reporter_id,
    coalesce(CASE WHEN rep.status <> 'disabled' THEN rep.username ELSE '' END, '')::text AS reporter_username,
    t.sender_email, t.suspicious, t.category, t.subject, t.state,
    coalesce(t.assignee_id::text, '')::text AS assignee_id,
    coalesce(asg.username, '')::text AS assignee_username,
    coalesce(t.related_task_id::text, '')::text AS related_task_id,
    t.revision, t.received_at, t.closed_at, t.created_at, t.updated_at
FROM platform.feedback_tickets t
LEFT JOIN identity.users rep ON rep.id = t.reporter_id
LEFT JOIN identity.users asg ON asg.id = t.assignee_id
WHERE (sqlc.arg(state)::text = '' OR t.state = sqlc.arg(state)::text
       OR (sqlc.arg(state)::text='open' AND t.state IN ('new','processing')))
  AND (sqlc.arg(source)::text = '' OR t.source = sqlc.arg(source)::text)
  AND (sqlc.arg(assignee_id)::text = '' OR t.assignee_id = nullif(sqlc.arg(assignee_id)::text, '')::uuid)
  AND (NOT sqlc.arg(suspicious_only)::boolean OR t.suspicious = true)
  AND (
      sqlc.arg(query)::text = ''
      OR strpos(lower(t.ticket_no || ' ' || t.subject || ' ' || t.sender_email), lower(sqlc.arg(query)::text)) > 0
  )
  AND (sqlc.arg(last_id)::text = '' OR (t.received_at, t.id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid))
ORDER BY t.received_at DESC, t.id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: GetAdminFeedbackTicket :one
SELECT
    t.id::text AS id, t.ticket_no, t.source,
    coalesce(t.reporter_id::text, '')::text AS reporter_id,
    coalesce(CASE WHEN rep.status <> 'disabled' THEN rep.username ELSE '' END, '')::text AS reporter_username,
    t.sender_email, t.external_message_id, t.auth_results, t.suspicious,
    t.category, t.subject, t.state,
    coalesce(t.assignee_id::text, '')::text AS assignee_id,
    coalesce(asg.username, '')::text AS assignee_username,
    coalesce(t.related_task_id::text, '')::text AS related_task_id,
    t.internal_note, t.revision, t.received_at, t.closed_at, t.created_at, t.updated_at
FROM platform.feedback_tickets t
LEFT JOIN identity.users rep ON rep.id = t.reporter_id
LEFT JOIN identity.users asg ON asg.id = t.assignee_id
WHERE t.id = sqlc.arg(id)::text::uuid;

-- name: LockFeedbackTicket :one
SELECT
    id::text AS id, ticket_no, source,
    coalesce(reporter_id::text, '')::text AS reporter_id,
    sender_email, external_message_id, category, subject, state,
    coalesce(assignee_id::text, '')::text AS assignee_id,
    coalesce(related_task_id::text, '')::text AS related_task_id,
    internal_note, revision, closed_at
FROM platform.feedback_tickets
WHERE id = sqlc.arg(id)::text::uuid
FOR UPDATE;

-- name: UpdateFeedbackTicket :one
UPDATE platform.feedback_tickets
SET state = sqlc.arg(state)::text,
    assignee_id = nullif(sqlc.arg(assignee_id)::text, '')::uuid,
    related_task_id = nullif(sqlc.arg(related_task_id)::text, '')::uuid,
    internal_note = sqlc.arg(internal_note)::text,
    closed_at = CASE
        WHEN sqlc.arg(state)::text IN ('resolved','spam') THEN coalesce(closed_at, now())
        ELSE NULL
    END,
    revision = revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND revision = sqlc.arg(expected)::int
RETURNING revision;

-- name: TouchFeedbackTicket :exec
UPDATE platform.feedback_tickets
SET state = CASE WHEN state = 'new' THEN 'processing' ELSE state END,
    revision = revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid;

-- name: ListFeedbackMessages :many
SELECT
    m.id::text AS id, m.ticket_id::text AS ticket_id, m.direction,
    coalesce(m.author_id::text, '')::text AS author_id,
    coalesce(CASE WHEN u.status <> 'disabled' THEN u.display_name ELSE '' END, '')::text AS author_name,
    m.body, m.delivery_state, m.created_at
FROM platform.feedback_messages m
LEFT JOIN identity.users u ON u.id = m.author_id
WHERE m.ticket_id = sqlc.arg(ticket_id)::text::uuid
ORDER BY m.created_at ASC, m.id ASC;

-- name: ListFeedbackAttachments :many
SELECT
    id::text AS id, ticket_id::text AS ticket_id, message_id::text AS message_id,
    coalesce(media_asset_id::text, '')::text AS media_asset_id,
    filename, mime_type, size_bytes, status, created_at
FROM platform.feedback_attachments
WHERE ticket_id = sqlc.arg(ticket_id)::text::uuid
ORDER BY id ASC;

-- name: FeedbackInboundMessage :one
SELECT id::text FROM platform.feedback_messages
WHERE ticket_id=sqlc.arg(ticket)::text::uuid AND id=sqlc.arg(message)::text::uuid AND direction='inbound';

-- name: GetFeedbackAttachmentBlob :one
SELECT fa.id::text AS id, fa.ticket_id::text AS ticket_id, fa.filename, fa.mime_type, fa.size_bytes,
       coalesce(b.id::text,'')::text AS blob_id
FROM platform.feedback_attachments fa
JOIN platform.feedback_tickets t ON t.id=fa.ticket_id
JOIN platform.feedback_messages m ON m.id=fa.message_id AND m.ticket_id=t.id
LEFT JOIN core.media_assets ma ON ma.id=fa.media_asset_id AND ma.module='feedback'
    AND ma.target_id=t.id AND ma.purpose='feedback_attachment' AND ma.state='active'
LEFT JOIN core.media_blobs b ON b.id=ma.blob_id AND b.state='ready'
WHERE fa.ticket_id=sqlc.arg(ticket_id)::text::uuid AND fa.id=sqlc.arg(att_id)::text::uuid
  AND fa.status='stored'
  AND (b.id IS NOT NULL OR (fa.media_asset_id IS NULL AND t.source='email' AND m.direction='inbound'));

-- name: CloseUserFeedbackTickets :exec
UPDATE platform.feedback_tickets
SET state = 'resolved',
    closed_at = coalesce(closed_at, now()),
    revision = revision + 1,
    updated_at = now()
WHERE reporter_id = sqlc.arg(uid)::text::uuid AND state IN ('new','processing');

-- name: ListExpiredFeedbackTickets :many
SELECT id::text AS id
FROM platform.feedback_tickets
WHERE closed_at IS NOT NULL AND closed_at <= now() - interval '12 months'
ORDER BY closed_at ASC, id ASC
LIMIT 100 FOR UPDATE SKIP LOCKED;

-- name: DeleteFeedbackTicket :exec
DELETE FROM platform.feedback_tickets WHERE id = sqlc.arg(id)::text::uuid;

-- name: TouchMemberFeedbackTicket :exec
UPDATE platform.feedback_tickets SET revision=revision+1,updated_at=now() WHERE id=sqlc.arg(id)::text::uuid;

-- name: RecoverInterruptedFeedbackDeliveries :exec
UPDATE platform.feedback_messages SET delivery_state='unknown'
WHERE direction='outbound' AND delivery_state='sending' AND created_at < now()-interval '15 minutes';

-- name: DeleteExpiredFeedbackTickets :exec
DELETE FROM platform.feedback_tickets WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[]);
