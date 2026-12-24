// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'privacy_patch.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PrivacyPatch _$PrivacyPatchFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['show_avatar', 'show_bio', 'show_school'],
    disallowNullValues: const ['show_avatar', 'show_bio', 'show_school'],
  );
  return PrivacyPatch(
    showAvatar: json['show_avatar'] as bool?,
    showBio: json['show_bio'] as bool?,
    showSchool: json['show_school'] as bool?,
  );
}

Map<String, dynamic> _$PrivacyPatchToJson(PrivacyPatch instance) =>
    <String, dynamic>{
      'show_avatar': ?instance.showAvatar,
      'show_bio': ?instance.showBio,
      'show_school': ?instance.showSchool,
    };
