// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'resource_moderation.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ResourceModeration _$ResourceModerationFromJson(Map<String, dynamic> json) {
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
  return ResourceModeration(
    action: ResourceModeration._read_action(json['action']),
    category: json['category'] as String?,
    expectedRevision: ResourceModeration._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$ResourceModerationToJson(ResourceModeration instance) =>
    <String, dynamic>{
      'action': ?ResourceModeration._write_action(instance.action),
      'category': ?instance.category,
      'expected_revision': ?ResourceModeration._write_expectedRevision(
        instance.expectedRevision,
      ),
      'reason': ?instance.reason,
    };
