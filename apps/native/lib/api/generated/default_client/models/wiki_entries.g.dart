// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_entries.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiEntries _$WikiEntriesFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return WikiEntries(
    items: (json['items'] as List<dynamic>)
        .map((e) => WikiEntry.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$WikiEntriesToJson(WikiEntries instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
