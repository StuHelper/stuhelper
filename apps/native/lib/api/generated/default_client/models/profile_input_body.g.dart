// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'profile_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ProfileInputBody _$ProfileInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'avatar_asset_id',
      'avatar_url',
      'bio',
      'clear_avatar',
      'display_name',
      'expected_revision',
      'group_card_consent',
      'preferred_locale',
      'preferred_school',
      'privacy_settings',
      'username',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'avatar_asset_id',
      'avatar_url',
      'bio',
      'clear_avatar',
      'display_name',
      'expected_revision',
      'group_card_consent',
      'preferred_locale',
      'preferred_school',
      'privacy_settings',
      'username',
    ],
  );
  return ProfileInputBody(
    avatarAssetId: json['avatar_asset_id'] as String?,
    avatarUrl: json['avatar_url'] as String?,
    bio: json['bio'] as String?,
    clearAvatar: json['clear_avatar'] as bool?,
    displayName: json['display_name'] as String?,
    expectedRevision: ProfileInputBody._read_expectedRevision(
      json['expected_revision'],
    ),
    groupCardConsent: json['group_card_consent'] == null
        ? null
        : GroupCardConsentPatch.fromJson(
            json['group_card_consent'] as Map<String, dynamic>,
          ),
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
      'avatar_asset_id': ?instance.avatarAssetId,
      'avatar_url': ?instance.avatarUrl,
      'bio': ?instance.bio,
      'clear_avatar': ?instance.clearAvatar,
      'display_name': ?instance.displayName,
      'expected_revision': ?ProfileInputBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'group_card_consent': ?instance.groupCardConsent?.toJson(),
      'preferred_locale': ?ProfileInputBody._write_preferredLocale(
        instance.preferredLocale,
      ),
      'preferred_school': ?instance.preferredSchool,
      'privacy_settings': ?instance.privacySettings?.toJson(),
      'username': ?instance.username,
    };
