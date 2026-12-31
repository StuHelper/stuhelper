// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'replace_role_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReplaceRoleInputBody _$ReplaceRoleInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['code', 'expected_revision', 'permissions', 'reason'],
    requiredKeys: const ['code', 'expected_revision', 'permissions'],
    disallowNullValues: const [
      'code',
      'expected_revision',
      'permissions',
      'reason',
    ],
  );
  return ReplaceRoleInputBody(
    code: json['code'] as String,
    expectedRevision: ReplaceRoleInputBody._read_expectedRevision(
      json['expected_revision'],
    ),
    permissions: (json['permissions'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$ReplaceRoleInputBodyToJson(
  ReplaceRoleInputBody instance,
) => <String, dynamic>{
  'code': instance.code,
  'expected_revision': ?ReplaceRoleInputBody._write_expectedRevision(
    instance.expectedRevision,
  ),
  'permissions': instance.permissions,
  'reason': ?instance.reason,
};
