// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'community_moderation.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommunityModeration _$CommunityModerationFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['action', 'expected_revision', 'reason'],
    requiredKeys: const ['action', 'expected_revision'],
    disallowNullValues: const ['action', 'expected_revision', 'reason'],
  );
  return CommunityModeration(
    action: CommunityModeration._read_action(json['action']),
    expectedRevision: CommunityModeration._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$CommunityModerationToJson(
  CommunityModeration instance,
) => <String, dynamic>{
  'action': ?CommunityModeration._write_action(instance.action),
  'expected_revision': ?CommunityModeration._write_expectedRevision(
    instance.expectedRevision,
  ),
  'reason': ?instance.reason,
};
