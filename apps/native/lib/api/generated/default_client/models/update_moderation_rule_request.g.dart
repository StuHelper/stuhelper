// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_moderation_rule_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateModerationRuleRequest _$UpdateModerationRuleRequestFromJson(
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
  return UpdateModerationRuleRequest(
    action: UpdateModerationRuleRequest._read_action(json['action']),
    contentKind: json['content_kind'] as String,
    expectedRevision: UpdateModerationRuleRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    matchMode: UpdateModerationRuleRequest._read_matchMode(json['match_mode']),
    reason: json['reason'] as String?,
    term: json['term'] as String?,
  );
}

Map<String, dynamic> _$UpdateModerationRuleRequestToJson(
  UpdateModerationRuleRequest instance,
) => <String, dynamic>{
  'action': ?UpdateModerationRuleRequest._write_action(instance.action),
  'content_kind': instance.contentKind,
  'expected_revision': ?UpdateModerationRuleRequest._write_expectedRevision(
    instance.expectedRevision,
  ),
  'match_mode': ?UpdateModerationRuleRequest._write_matchMode(
    instance.matchMode,
  ),
  'reason': ?instance.reason,
  'term': ?instance.term,
};
