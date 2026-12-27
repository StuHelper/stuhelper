// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_history.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiHistory _$WikiHistoryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return WikiHistory(
    items: (json['items'] as List<dynamic>)
        .map((e) => WikiVersion.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$WikiHistoryToJson(WikiHistory instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
