// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'profile_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ProfileInputBody _$ProfileInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'avatar_url',
      'bio',
      'display_name',
      'preferred_locale',
      'preferred_school',
      'privacy_settings',
      'username',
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
  return ProfileInputBody(
    avatarUrl: json['avatar_url'] as String?,
    bio: json['bio'] as String?,
    displayName: json['display_name'] as String?,
    preferredLocale: ProfileInputBody._read_preferredLocale(
      json['preferred_locale'],
    ),
    preferredSchool: json['preferred_school'] as String?,
    privacySettings: json['privacy_settings'] == null
        ? null
        : PrivacyPatch.fromJson(
            json['privacy_settings'] as Map<String, dynamic>,
          ),
    username: json['username'] as String?,
  );
}

Map<String, dynamic> _$ProfileInputBodyToJson(ProfileInputBody instance) =>
    <String, dynamic>{
      'avatar_url': ?instance.avatarUrl,
      'bio': ?instance.bio,
      'display_name': ?instance.displayName,
      'preferred_locale': ?ProfileInputBody._write_preferredLocale(
        instance.preferredLocale,
      ),
      'preferred_school': ?instance.preferredSchool,
      'privacy_settings': ?instance.privacySettings?.toJson(),
      'username': ?instance.username,
    };
