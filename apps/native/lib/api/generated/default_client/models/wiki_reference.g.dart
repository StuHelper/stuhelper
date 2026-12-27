// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_reference.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiReference _$WikiReferenceFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'short_code', 'slug', 'title'],
    requiredKeys: const ['id', 'short_code', 'slug', 'title'],
    disallowNullValues: const ['id', 'short_code', 'slug', 'title'],
  );
  return WikiReference(
    id: json['id'] as String,
    shortCode: json['short_code'] as String,
    slug: json['slug'] as String,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$WikiReferenceToJson(WikiReference instance) =>
    <String, dynamic>{
      'id': instance.id,
      'short_code': instance.shortCode,
      'slug': instance.slug,
      'title': instance.title,
    };
