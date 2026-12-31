// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'comment_moderation.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommentModeration _$CommentModerationFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['action', 'expected_revision', 'reason'],
    requiredKeys: const ['action', 'expected_revision'],
    disallowNullValues: const ['action', 'expected_revision', 'reason'],
  );
  return CommentModeration(
    action: CommentModeration._read_action(json['action']),
    expectedRevision: CommentModeration._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$CommentModerationToJson(CommentModeration instance) =>
    <String, dynamic>{
      'action': ?CommentModeration._write_action(instance.action),
      'expected_revision': ?CommentModeration._write_expectedRevision(
        instance.expectedRevision,
      ),
      'reason': ?instance.reason,
    };
