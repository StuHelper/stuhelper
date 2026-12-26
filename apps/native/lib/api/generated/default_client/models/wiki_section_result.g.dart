// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_section_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiSectionResult _$WikiSectionResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'revision'],
    requiredKeys: const ['id', 'revision'],
    disallowNullValues: const ['id', 'revision'],
  );
  return WikiSectionResult(
    id: json['id'] as String,
    revision: WikiSectionResult._read_revision(json['revision']),
  );
}

Map<String, dynamic> _$WikiSectionResultToJson(WikiSectionResult instance) =>
    <String, dynamic>{
      'id': instance.id,
      'revision': ?WikiSectionResult._write_revision(instance.revision),
    };
