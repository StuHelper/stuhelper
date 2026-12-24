// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'notification_params.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NotificationParams _$NotificationParamsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['module', 'role_code', 'school'],
    disallowNullValues: const ['module', 'role_code', 'school'],
  );
  return NotificationParams(
    module: json['module'] as String?,
    roleCode: json['role_code'] as String?,
    school: json['school'] as String?,
  );
}

Map<String, dynamic> _$NotificationParamsToJson(NotificationParams instance) =>
    <String, dynamic>{
      'module': ?instance.module,
      'role_code': ?instance.roleCode,
      'school': ?instance.school,
    };
