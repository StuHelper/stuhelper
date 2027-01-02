// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'directory_action.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DirectoryAction _$DirectoryActionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['action', 'expected_revision', 'policy', 'reason'],
    requiredKeys: const ['action', 'expected_revision'],
    disallowNullValues: const [
      'action',
      'expected_revision',
      'policy',
      'reason',
    ],
  );
  return DirectoryAction(
    action: DirectoryAction._read_action(json['action']),
    expectedRevision: DirectoryAction._read_expectedRevision(
      json['expected_revision'],
    ),
    policy: json['policy'] == null
        ? null
        : DirectoryPolicy.fromJson(json['policy'] as Map<String, dynamic>),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$DirectoryActionToJson(DirectoryAction instance) =>
    <String, dynamic>{
      'action': ?DirectoryAction._write_action(instance.action),
      'expected_revision': ?DirectoryAction._write_expectedRevision(
        instance.expectedRevision,
      ),
      'policy': ?instance.policy?.toJson(),
      'reason': ?instance.reason,
    };
