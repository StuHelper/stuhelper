// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_patrol.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiPatrol _$WikiPatrolFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor', 'sections'],
    requiredKeys: const ['items', 'sections'],
    disallowNullValues: const ['items', 'next_cursor', 'sections'],
  );
  return WikiPatrol(
    items: (json['items'] as List<dynamic>)
        .map((e) => WikiPendingPage.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
    sections: (json['sections'] as List<dynamic>)
        .map((e) => WikiPatrolSection.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiPatrolToJson(WikiPatrol instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
      'sections': instance.sections.map((e) => e.toJson()).toList(),
    };
