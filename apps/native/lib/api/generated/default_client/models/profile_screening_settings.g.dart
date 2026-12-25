// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'profile_screening_settings.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ProfileScreeningSettings _$ProfileScreeningSettingsFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'avatar_enabled',
      'avatar_rule',
      'nickname_enabled',
      'nickname_rule',
      'revision',
      'updated_at',
    ],
    requiredKeys: const [
      'avatar_enabled',
      'avatar_rule',
      'nickname_enabled',
      'nickname_rule',
      'revision',
      'updated_at',
    ],
    disallowNullValues: const [
      'avatar_enabled',
      'avatar_rule',
      'nickname_enabled',
      'nickname_rule',
      'revision',
      'updated_at',
    ],
  );
  return ProfileScreeningSettings(
    avatarEnabled: json['avatar_enabled'] as bool,
    avatarRule: ProfileScreeningSettings._read_avatarRule(json['avatar_rule']),
    nicknameEnabled: json['nickname_enabled'] as bool,
    nicknameRule: ProfileScreeningSettings._read_nicknameRule(
      json['nickname_rule'],
    ),
    revision: ProfileScreeningSettings._read_revision(json['revision']),
    updatedAt: ProfileScreeningSettings._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$ProfileScreeningSettingsToJson(
  ProfileScreeningSettings instance,
) => <String, dynamic>{
  'avatar_enabled': instance.avatarEnabled,
  'avatar_rule': ?ProfileScreeningSettings._write_avatarRule(
    instance.avatarRule,
  ),
  'nickname_enabled': instance.nicknameEnabled,
  'nickname_rule': ?ProfileScreeningSettings._write_nicknameRule(
    instance.nicknameRule,
  ),
  'revision': ?ProfileScreeningSettings._write_revision(instance.revision),
  'updated_at': ?ProfileScreeningSettings._write_updatedAt(instance.updatedAt),
};
