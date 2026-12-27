-- name: PublishedWikiEntries :many
-- A manifest covers the entire school, even when its caller filters the list.
-- Only a scoped, exact page/revision pair may request a body.
SELECT e.page_id::text AS page_id, e.revision_id::text AS revision_id, encode(r.content_hash, 'hex')::text AS content_hash,
       e.parser_version, v.short_code, v.title, v.slug, v.section_id::text AS section_id, s.names AS section_names,
       v.campus_slug, coalesce(v.parent_id::text, '')::text AS parent_id, v.published_at,
       CASE WHEN sqlc.arg(with_body)::bool THEN r.markdown ELSE '' END::text AS markdown
FROM core.visible_wiki_evidence e
JOIN core.visible_wiki_pages v ON v.id=e.page_id AND v.active_revision_id=e.revision_id AND v.school_id=e.school_id
JOIN core.wiki_revisions r ON r.page_id=e.page_id AND r.id=e.revision_id
JOIN core.wiki_sections s ON s.id=v.section_id AND s.school_id=v.school_id
WHERE v.school_id=sqlc.arg(school_id)::text::uuid AND e.parser_version=sqlc.arg(parser_version)::int
  AND (NOT sqlc.arg(with_body)::bool OR (
    (sqlc.arg(campus)::text = '' OR v.campus_slug IN ('', sqlc.arg(campus)))
    AND (sqlc.arg(section)::text='' OR v.section_id=nullif(sqlc.arg(section),'')::uuid)
    AND (e.page_id,e.revision_id) IN (
      SELECT unnest(sqlc.arg(pages)::text[]::uuid[]), unnest(sqlc.arg(revisions)::text[]::uuid[])
    )
  ))
ORDER BY e.page_id, e.revision_id;

-- name: UnverifiedRelatedPages :many
SELECT v.short_code, v.title, v.published_at
FROM core.visible_wiki_pages v
JOIN core.wiki_controls x ON x.page_id=v.id AND x.revision_id=v.active_revision_id
WHERE v.school_id=sqlc.arg(school_id)::text::uuid AND NOT v.ai_hold AND x.checked_at IS NULL AND NOT x.suppressed
  AND (sqlc.arg(campus)::text = '' OR v.campus_slug IN ('', sqlc.arg(campus)))
  AND (sqlc.arg(section)::text='' OR v.section_id=nullif(sqlc.arg(section),'')::uuid)
  AND (sqlc.arg(keyword)::text='' OR strpos(lower(v.title),lower(sqlc.arg(keyword)))>0)
ORDER BY v.published_at DESC, v.id DESC;

-- name: WikiRevisionAuthor :one
SELECT coalesce((SELECT author_id::text FROM core.wiki_credits
                 WHERE revision_id=sqlc.arg(revision)::text::uuid),'')::text AS author;
