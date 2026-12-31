// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'role_view.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RoleView _$RoleViewFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'code',
      'id',
      'is_system',
      'permissions',
      'reserved',
      'revision',
    ],
    requiredKeys: const [
      'code',
      'id',
      'is_system',
      'permissions',
      'reserved',
      'revision',
    ],
    disallowNullValues: const [
      'code',
      'id',
      'is_system',
      'reserved',
      'revision',
    ],
  );
  return RoleView(
    code: json['code'] as String,
    id: json['id'] as String,
    isSystem: json['is_system'] as bool,
    permissions: (json['permissions'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    reserved: json['reserved'] as bool,
    revision: RoleView._read_revision(json['revision']),
  );
}

Map<String, dynamic> _$RoleViewToJson(RoleView instance) => <String, dynamic>{
  'code': instance.code,
  'id': instance.id,
  'is_system': instance.isSystem,
  'permissions': instance.permissions,
  'reserved': instance.reserved,
  'revision': ?RoleView._write_revision(instance.revision),
};
