// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_new_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiNewPage _$WikiNewPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'revision', 'short_code'],
    requiredKeys: const ['id', 'revision', 'short_code'],
    disallowNullValues: const ['id', 'revision', 'short_code'],
  );
  return WikiNewPage(
    id: json['id'] as String,
    revision: WikiNewPage._read_revision(json['revision']),
    shortCode: json['short_code'] as String,
  );
}

Map<String, dynamic> _$WikiNewPageToJson(WikiNewPage instance) =>
    <String, dynamic>{
      'id': instance.id,
      'revision': ?WikiNewPage._write_revision(instance.revision),
      'short_code': instance.shortCode,
    };
