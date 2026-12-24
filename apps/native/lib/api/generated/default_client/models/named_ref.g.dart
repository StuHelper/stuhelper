// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'named_ref.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NamedRef _$NamedRefFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'name'],
    requiredKeys: const ['id', 'name'],
    disallowNullValues: const ['id', 'name'],
  );
  return NamedRef(id: json['id'] as String, name: json['name'] as String);
}

Map<String, dynamic> _$NamedRefToJson(NamedRef instance) => <String, dynamic>{
  'id': instance.id,
  'name': instance.name,
};
