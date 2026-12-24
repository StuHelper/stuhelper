// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_moderate_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminModerateBody _$AdminModerateBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['action', 'category', 'expected_revision', 'reason'],
    requiredKeys: const ['action', 'expected_revision'],
    disallowNullValues: const [
      'action',
      'category',
      'expected_revision',
      'reason',
    ],
  );
  return AdminModerateBody(
    action: AdminModerateBody._read_action(json['action']),
    category: json['category'] as String?,
    expectedRevision: AdminModerateBody._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$AdminModerateBodyToJson(AdminModerateBody instance) =>
    <String, dynamic>{
      'action': ?AdminModerateBody._write_action(instance.action),
      'category': ?instance.category,
      'expected_revision': ?AdminModerateBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'reason': ?instance.reason,
    };
