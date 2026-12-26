// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_heading.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiHeading _$WikiHeadingFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['anchor', 'level', 'text'],
    requiredKeys: const ['anchor', 'level', 'text'],
    disallowNullValues: const ['anchor', 'level', 'text'],
  );
  return WikiHeading(
    anchor: json['anchor'] as String,
    level: WikiHeading._read_level(json['level']),
    text: json['text'] as String,
  );
}

Map<String, dynamic> _$WikiHeadingToJson(WikiHeading instance) =>
    <String, dynamic>{
      'anchor': instance.anchor,
      'level': ?WikiHeading._write_level(instance.level),
      'text': instance.text,
    };
