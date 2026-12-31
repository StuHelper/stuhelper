// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'delete_role_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeleteRoleInputBody _$DeleteRoleInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'reason'],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const ['expected_revision', 'reason'],
  );
  return DeleteRoleInputBody(
    expectedRevision: DeleteRoleInputBody._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$DeleteRoleInputBodyToJson(
  DeleteRoleInputBody instance,
) => <String, dynamic>{
  'expected_revision': ?DeleteRoleInputBody._write_expectedRevision(
    instance.expectedRevision,
  ),
  'reason': ?instance.reason,
};
