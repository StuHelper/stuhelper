// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'attribute_field.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AttributeField _$AttributeFieldFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'choices',
      'filterable',
      'groupable',
      'key',
      'names',
      'type',
    ],
    requiredKeys: const ['key', 'names', 'type'],
    disallowNullValues: const [
      'choices',
      'filterable',
      'groupable',
      'key',
      'names',
      'type',
    ],
  );
  return AttributeField(
    choices: (json['choices'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    filterable: json['filterable'] as bool?,
    groupable: json['groupable'] as bool?,
    key: json['key'] as String,
    names: Map<String, String>.from(json['names'] as Map),
    type: AttributeField._read_type(json['type']),
  );
}

Map<String, dynamic> _$AttributeFieldToJson(AttributeField instance) =>
    <String, dynamic>{
      'choices': ?instance.choices,
      'filterable': ?instance.filterable,
      'groupable': ?instance.groupable,
      'key': instance.key,
      'names': instance.names,
      'type': ?AttributeField._write_type(instance.type),
    };
