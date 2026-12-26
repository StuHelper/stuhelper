// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'moderation_policy_value.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ModerationPolicyValue _$ModerationPolicyValueFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'action',
      'content_kind',
      'match_mode',
      'reason',
      'term',
    ],
    requiredKeys: const ['action', 'content_kind'],
    disallowNullValues: const [
      'action',
      'content_kind',
      'match_mode',
      'reason',
      'term',
    ],
  );
  return ModerationPolicyValue(
    action: ModerationPolicyValue._read_action(json['action']),
    contentKind: json['content_kind'] as String,
    matchMode: ModerationPolicyValue._read_matchMode(json['match_mode']),
    reason: json['reason'] as String?,
    term: json['term'] as String?,
  );
}

Map<String, dynamic> _$ModerationPolicyValueToJson(
  ModerationPolicyValue instance,
) => <String, dynamic>{
  'action': ?ModerationPolicyValue._write_action(instance.action),
  'content_kind': instance.contentKind,
  'match_mode': ?ModerationPolicyValue._write_matchMode(instance.matchMode),
  'reason': ?instance.reason,
  'term': ?instance.term,
};
