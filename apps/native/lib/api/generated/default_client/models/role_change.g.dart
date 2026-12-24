// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'role_change.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RoleChange _$RoleChangeFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['code', 'permissions', 'reason'],
    requiredKeys: const ['code', 'permissions'],
    disallowNullValues: const ['code', 'permissions', 'reason'],
  );
  return RoleChange(
    code: json['code'] as String,
    permissions: (json['permissions'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$RoleChangeToJson(RoleChange instance) =>
    <String, dynamic>{
      'code': instance.code,
      'permissions': instance.permissions,
      'reason': ?instance.reason,
    };
