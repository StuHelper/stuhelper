// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_search_results.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiSearchResults _$WikiSearchResultsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return WikiSearchResults(
    items: (json['items'] as List<dynamic>)
        .map((e) => WikiSearchHit.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$WikiSearchResultsToJson(WikiSearchResults instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
