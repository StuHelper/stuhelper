// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_search_hit.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiSearchHit _$WikiSearchHitFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'id',
      'section_id',
      'section_name',
      'short_code',
      'title',
    ],
    requiredKeys: const [
      'id',
      'section_id',
      'section_name',
      'short_code',
      'title',
    ],
    disallowNullValues: const [
      'id',
      'section_id',
      'section_name',
      'short_code',
      'title',
    ],
  );
  return WikiSearchHit(
    id: json['id'] as String,
    sectionId: json['section_id'] as String,
    sectionName: json['section_name'] as String,
    shortCode: json['short_code'] as String,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$WikiSearchHitToJson(WikiSearchHit instance) =>
    <String, dynamic>{
      'id': instance.id,
      'section_id': instance.sectionId,
      'section_name': instance.sectionName,
      'short_code': instance.shortCode,
      'title': instance.title,
    };
