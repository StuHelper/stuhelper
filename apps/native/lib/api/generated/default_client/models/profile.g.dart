// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'profile.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Profile _$ProfileFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'avatar_url',
      'bio',
      'closure_effective_at',
      'display_name',
      'preferred_locale',
      'preferred_school',
      'privacy_settings',
      'username',
      'username_changed_at',
    ],
    requiredKeys: const [
      'avatar_url',
      'bio',
      'closure_effective_at',
      'display_name',
      'preferred_locale',
      'preferred_school',
      'privacy_settings',
      'username',
      'username_changed_at',
    ],
    disallowNullValues: const [
      'avatar_url',
      'bio',
      'display_name',
      'preferred_locale',
      'preferred_school',
      'privacy_settings',
      'username',
    ],
  );
  return Profile(
    avatarUrl: json['avatar_url'] as String,
    bio: json['bio'] as String,
    closureEffectiveAt: Profile._read_closureEffectiveAt(
      json['closure_effective_at'],
    ),
    displayName: json['display_name'] as String,
    preferredLocale: json['preferred_locale'] as String,
    preferredSchool: json['preferred_school'] as String,
    privacySettings: Privacy.fromJson(
      json['privacy_settings'] as Map<String, dynamic>,
    ),
    username: json['username'] as String,
    usernameChangedAt: Profile._read_usernameChangedAt(
      json['username_changed_at'],
    ),
  );
}

Map<String, dynamic> _$ProfileToJson(Profile instance) => <String, dynamic>{
  'avatar_url': instance.avatarUrl,
  'bio': instance.bio,
  'closure_effective_at': Profile._write_closureEffectiveAt(
    instance.closureEffectiveAt,
  ),
  'display_name': instance.displayName,
  'preferred_locale': instance.preferredLocale,
  'preferred_school': instance.preferredSchool,
  'privacy_settings': instance.privacySettings.toJson(),
  'username': instance.username,
  'username_changed_at': Profile._write_usernameChangedAt(
    instance.usernameChangedAt,
  ),
};
