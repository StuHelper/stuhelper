// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'profile.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Profile _$ProfileFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'avatar_asset_id',
      'avatar_review_state',
      'avatar_url',
      'bio',
      'closure_effective_at',
      'display_name',
      'display_name_review_state',
      'group_card_consent',
      'pending_avatar_asset_id',
      'pending_display_name',
      'preferred_locale',
      'preferred_school',
      'privacy_settings',
      'profile_revision',
      'username',
      'username_changed_at',
    ],
    requiredKeys: const [
      'avatar_review_state',
      'avatar_url',
      'bio',
      'closure_effective_at',
      'display_name',
      'display_name_review_state',
      'group_card_consent',
      'preferred_locale',
      'preferred_school',
      'privacy_settings',
      'profile_revision',
      'username',
      'username_changed_at',
    ],
    disallowNullValues: const [
      'avatar_asset_id',
      'avatar_review_state',
      'avatar_url',
      'bio',
      'display_name',
      'display_name_review_state',
      'group_card_consent',
      'pending_avatar_asset_id',
      'pending_display_name',
      'preferred_locale',
      'preferred_school',
      'privacy_settings',
      'profile_revision',
      'username',
    ],
  );
  return Profile(
    avatarAssetId: json['avatar_asset_id'] as String?,
    avatarReviewState: Profile._read_avatarReviewState(
      json['avatar_review_state'],
    ),
    avatarUrl: json['avatar_url'] as String,
    bio: json['bio'] as String,
    closureEffectiveAt: Profile._read_closureEffectiveAt(
      json['closure_effective_at'],
    ),
    displayName: json['display_name'] as String,
    displayNameReviewState: Profile._read_displayNameReviewState(
      json['display_name_review_state'],
    ),
    groupCardConsent: GroupCardConsent.fromJson(
      json['group_card_consent'] as Map<String, dynamic>,
    ),
    pendingAvatarAssetId: json['pending_avatar_asset_id'] as String?,
    pendingDisplayName: json['pending_display_name'] as String?,
    preferredLocale: json['preferred_locale'] as String,
    preferredSchool: json['preferred_school'] as String,
    privacySettings: Privacy.fromJson(
      json['privacy_settings'] as Map<String, dynamic>,
    ),
    profileRevision: Profile._read_profileRevision(json['profile_revision']),
    username: json['username'] as String,
    usernameChangedAt: Profile._read_usernameChangedAt(
      json['username_changed_at'],
    ),
  );
}

Map<String, dynamic> _$ProfileToJson(Profile instance) => <String, dynamic>{
  'avatar_asset_id': ?instance.avatarAssetId,
  'avatar_review_state': ?Profile._write_avatarReviewState(
    instance.avatarReviewState,
  ),
  'avatar_url': instance.avatarUrl,
  'bio': instance.bio,
  'closure_effective_at': Profile._write_closureEffectiveAt(
    instance.closureEffectiveAt,
  ),
  'display_name': instance.displayName,
  'display_name_review_state': ?Profile._write_displayNameReviewState(
    instance.displayNameReviewState,
  ),
  'group_card_consent': instance.groupCardConsent.toJson(),
  'pending_avatar_asset_id': ?instance.pendingAvatarAssetId,
  'pending_display_name': ?instance.pendingDisplayName,
  'preferred_locale': instance.preferredLocale,
  'preferred_school': instance.preferredSchool,
  'privacy_settings': instance.privacySettings.toJson(),
  'profile_revision': ?Profile._write_profileRevision(instance.profileRevision),
  'username': instance.username,
  'username_changed_at': Profile._write_usernameChangedAt(
    instance.usernameChangedAt,
  ),
};
