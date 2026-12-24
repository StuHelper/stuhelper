// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'roles_row.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RolesRow _$RolesRowFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['code', 'id', 'is_system', 'permissions'],
    requiredKeys: const ['code', 'id', 'is_system', 'permissions'],
    disallowNullValues: const ['code', 'id', 'is_system'],
  );
  return RolesRow(
    code: json['code'] as String,
    id: json['id'] as String,
    isSystem: json['is_system'] as bool,
    permissions: (json['permissions'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
  );
}

Map<String, dynamic> _$RolesRowToJson(RolesRow instance) => <String, dynamic>{
  'code': instance.code,
  'id': instance.id,
  'is_system': instance.isSystem,
  'permissions': instance.permissions,
};
