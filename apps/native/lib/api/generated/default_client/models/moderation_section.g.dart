// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'moderation_section.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ModerationSection _$ModerationSectionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'names', 'slug'],
    requiredKeys: const ['id', 'names', 'slug'],
    disallowNullValues: const ['id', 'names', 'slug'],
  );
  return ModerationSection(
    id: json['id'] as String,
    names: Map<String, String>.from(json['names'] as Map),
    slug: json['slug'] as String,
  );
}

Map<String, dynamic> _$ModerationSectionToJson(ModerationSection instance) =>
    <String, dynamic>{
      'id': instance.id,
      'names': instance.names,
      'slug': instance.slug,
    };
