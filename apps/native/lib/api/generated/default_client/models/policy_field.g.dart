// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'policy_field.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PolicyField _$PolicyFieldFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['choices', 'key', 'kind', 'max', 'min', 'title'],
    requiredKeys: const ['key', 'kind', 'title'],
    disallowNullValues: const ['key', 'kind', 'max', 'min', 'title'],
  );
  return PolicyField(
    choices: (json['choices'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    key: json['key'] as String,
    kind: json['kind'] as String,
    max: PolicyField._read_max(json['max']),
    min: PolicyField._read_min(json['min']),
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$PolicyFieldToJson(PolicyField instance) =>
    <String, dynamic>{
      'choices': ?instance.choices,
      'key': instance.key,
      'kind': instance.kind,
      'max': ?PolicyField._write_max(instance.max),
      'min': ?PolicyField._write_min(instance.min),
      'title': instance.title,
    };
