// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_screening_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateScreeningInputBody _$UpdateScreeningInputBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'avatar_enabled',
      'avatar_rule',
      'expected_revision',
      'nickname_enabled',
      'nickname_rule',
      'reason',
    ],
    requiredKeys: const [
      'avatar_enabled',
      'avatar_rule',
      'expected_revision',
      'nickname_enabled',
      'nickname_rule',
    ],
    disallowNullValues: const [
      'avatar_enabled',
      'avatar_rule',
      'expected_revision',
      'nickname_enabled',
      'nickname_rule',
      'reason',
    ],
  );
  return UpdateScreeningInputBody(
    avatarEnabled: json['avatar_enabled'] as bool,
    avatarRule: UpdateScreeningInputBody._read_avatarRule(json['avatar_rule']),
    expectedRevision: UpdateScreeningInputBody._read_expectedRevision(
      json['expected_revision'],
    ),
    nicknameEnabled: json['nickname_enabled'] as bool,
    nicknameRule: UpdateScreeningInputBody._read_nicknameRule(
      json['nickname_rule'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$UpdateScreeningInputBodyToJson(
  UpdateScreeningInputBody instance,
) => <String, dynamic>{
  'avatar_enabled': instance.avatarEnabled,
  'avatar_rule': ?UpdateScreeningInputBody._write_avatarRule(
    instance.avatarRule,
  ),
  'expected_revision': ?UpdateScreeningInputBody._write_expectedRevision(
    instance.expectedRevision,
  ),
  'nickname_enabled': instance.nicknameEnabled,
  'nickname_rule': ?UpdateScreeningInputBody._write_nicknameRule(
    instance.nicknameRule,
  ),
  'reason': ?instance.reason,
};
