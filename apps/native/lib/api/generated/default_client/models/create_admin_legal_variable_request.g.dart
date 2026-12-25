// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_admin_legal_variable_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateAdminLegalVariableRequest _$CreateAdminLegalVariableRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['description', 'key', 'reason', 'value'],
    requiredKeys: const ['description', 'key', 'value'],
    disallowNullValues: const ['description', 'key', 'reason', 'value'],
  );
  return CreateAdminLegalVariableRequest(
    description: json['description'] as String,
    key: json['key'] as String,
    reason: json['reason'] as String?,
    value: json['value'] as String,
  );
}

Map<String, dynamic> _$CreateAdminLegalVariableRequestToJson(
  CreateAdminLegalVariableRequest instance,
) => <String, dynamic>{
  'description': instance.description,
  'key': instance.key,
  'reason': ?instance.reason,
  'value': instance.value,
};
