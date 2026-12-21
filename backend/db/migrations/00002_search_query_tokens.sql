-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION core.search_query_tokens(texts text[]) RETURNS text[]
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    -- Bigrams already imply every character of a multi-character term.
    SELECT COALESCE(array_agg(DISTINCT substring(word FROM pos FOR 2)), '{}'::text[])
    FROM unnest(texts) AS raw
    CROSS JOIN LATERAL unnest(regexp_split_to_array(lower(trim(raw)), '\s+')) AS word
    CROSS JOIN LATERAL generate_series(1, greatest(1, length(word) - 1)) AS pos
    WHERE word <> ''
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION core.search_query_tokens(text[]);
