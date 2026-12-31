// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'roles_row.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RolesRow _$RolesRowFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['code', 'id', 'is_system', 'permissions', 'revision'],
    requiredKeys: const ['code', 'id', 'is_system', 'permissions', 'revision'],
    disallowNullValues: const ['code', 'id', 'is_system', 'revision'],
  );
  return RolesRow(
    code: json['code'] as String,
    id: json['id'] as String,
    isSystem: json['is_system'] as bool,
    permissions: (json['permissions'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    revision: RolesRow._read_revision(json['revision']),
  );
}

Map<String, dynamic> _$RolesRowToJson(RolesRow instance) => <String, dynamic>{
  'code': instance.code,
  'id': instance.id,
  'is_system': instance.isSystem,
  'permissions': instance.permissions,
  'revision': ?RolesRow._write_revision(instance.revision),
};
