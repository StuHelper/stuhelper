// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_app_state_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminAppStateBody _$AdminAppStateBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['action', 'expected_revision', 'reason'],
    requiredKeys: const ['action', 'expected_revision'],
    disallowNullValues: const ['action', 'expected_revision', 'reason'],
  );
  return AdminAppStateBody(
    action: AdminAppStateBody._read_action(json['action']),
    expectedRevision: AdminAppStateBody._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$AdminAppStateBodyToJson(AdminAppStateBody instance) =>
    <String, dynamic>{
      'action': ?AdminAppStateBody._write_action(instance.action),
      'expected_revision': ?AdminAppStateBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'reason': ?instance.reason,
    };
