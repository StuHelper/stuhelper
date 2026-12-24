// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'field2.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Field2 _$Field2FromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['key', 'value'],
    requiredKeys: const ['key', 'value'],
    disallowNullValues: const ['key', 'value'],
  );
  return Field2(key: json['key'] as String, value: json['value'] as String);
}

Map<String, dynamic> _$Field2ToJson(Field2 instance) => <String, dynamic>{
  'key': instance.key,
  'value': instance.value,
};
