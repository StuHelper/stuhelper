// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'policy.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Policy _$PolicyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'choices',
      'configured',
      'default',
      'description',
      'effective',
      'fields',
      'key',
      'kind',
      'max',
      'min',
      'revision',
      'school',
      'title',
    ],
    requiredKeys: const [
      'configured',
      'default',
      'description',
      'effective',
      'key',
      'kind',
      'revision',
      'school',
      'title',
    ],
    disallowNullValues: const [
      'description',
      'key',
      'kind',
      'max',
      'min',
      'revision',
      'school',
      'title',
    ],
  );
  return Policy(
    choices: (json['choices'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    configured: json['configured'],
    default2: json['default'],
    description: json['description'] as String,
    effective: json['effective'],
    fields: (json['fields'] as List<dynamic>?)
        ?.map((e) => PolicyField.fromJson(e as Map<String, dynamic>))
        .toList(),
    key: json['key'] as String,
    kind: json['kind'] as String,
    max: Policy._read_max(json['max']),
    min: Policy._read_min(json['min']),
    revision: Policy._read_revision(json['revision']),
    school: json['school'] as bool,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$PolicyToJson(Policy instance) => <String, dynamic>{
  'choices': ?instance.choices,
  'configured': instance.configured,
  'default': instance.default2,
  'description': instance.description,
  'effective': instance.effective,
  'fields': ?instance.fields?.map((e) => e.toJson()).toList(),
  'key': instance.key,
  'kind': instance.kind,
  'max': ?Policy._write_max(instance.max),
  'min': ?Policy._write_min(instance.min),
  'revision': ?Policy._write_revision(instance.revision),
  'school': instance.school,
  'title': instance.title,
};
