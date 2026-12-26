// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_moderation_term_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateModerationTermRequest _$UpdateModerationTermRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'action',
      'content_kind',
      'expected_revision',
      'match_mode',
      'reason',
      'term',
    ],
    requiredKeys: const ['action', 'content_kind', 'expected_revision'],
    disallowNullValues: const [
      'action',
      'content_kind',
      'expected_revision',
      'match_mode',
      'reason',
      'term',
    ],
  );
  return UpdateModerationTermRequest(
    action: UpdateModerationTermRequest._read_action(json['action']),
    contentKind: json['content_kind'] as String,
    expectedRevision: UpdateModerationTermRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    matchMode: UpdateModerationTermRequest._read_matchMode(json['match_mode']),
    reason: json['reason'] as String?,
    term: json['term'] as String?,
  );
}

Map<String, dynamic> _$UpdateModerationTermRequestToJson(
  UpdateModerationTermRequest instance,
) => <String, dynamic>{
  'action': ?UpdateModerationTermRequest._write_action(instance.action),
  'content_kind': instance.contentKind,
  'expected_revision': ?UpdateModerationTermRequest._write_expectedRevision(
    instance.expectedRevision,
  ),
  'match_mode': ?UpdateModerationTermRequest._write_matchMode(
    instance.matchMode,
  ),
  'reason': ?instance.reason,
  'term': ?instance.term,
};
