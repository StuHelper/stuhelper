package appcore

// HybridSearchSQL takes trusted SQL expressions and a bind placeholder. Keep
// the array identical to the token and trigram indexes, including field order.
func HybridSearchSQL(arrayExpr, tsvCol, param string) string {
	text := "core.join_text(" + arrayExpr + ")"
	match := `(core.search_tokens(` + arrayExpr + `) @> core.search_query_tokens(ARRAY[` + param + `::text])
 AND NOT EXISTS (SELECT FROM unnest(regexp_split_to_array(` + param + `, '\s+')) AS term
 WHERE strpos(lower(` + text + `),lower(term))=0))
 OR (length(` + param + `)>=3 AND ` + param + `::text OPERATOR(extensions.<%) ` + text + `)`
	if tsvCol != "" {
		match += " OR " + tsvCol + " @@ plainto_tsquery('simple'," + param + ")"
	}
	return "(" + match + ")"
}
