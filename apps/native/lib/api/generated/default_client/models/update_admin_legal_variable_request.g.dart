// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_admin_legal_variable_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateAdminLegalVariableRequest _$UpdateAdminLegalVariableRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['description', 'expected_revision', 'reason', 'value'],
    requiredKeys: const ['description', 'expected_revision', 'value'],
    disallowNullValues: const [
      'description',
      'expected_revision',
      'reason',
      'value',
    ],
  );
  return UpdateAdminLegalVariableRequest(
    description: json['description'] as String,
    expectedRevision: UpdateAdminLegalVariableRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
    value: json['value'] as String,
  );
}

Map<String, dynamic> _$UpdateAdminLegalVariableRequestToJson(
  UpdateAdminLegalVariableRequest instance,
) => <String, dynamic>{
  'description': instance.description,
  'expected_revision': ?UpdateAdminLegalVariableRequest._write_expectedRevision(
    instance.expectedRevision,
  ),
  'reason': ?instance.reason,
  'value': instance.value,
};
