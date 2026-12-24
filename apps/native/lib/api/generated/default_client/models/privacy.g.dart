// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'privacy.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Privacy _$PrivacyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['show_avatar', 'show_bio', 'show_school'],
    requiredKeys: const ['show_avatar', 'show_bio', 'show_school'],
    disallowNullValues: const ['show_avatar', 'show_bio', 'show_school'],
  );
  return Privacy(
    showAvatar: json['show_avatar'] as bool,
    showBio: json['show_bio'] as bool,
    showSchool: json['show_school'] as bool,
  );
}

Map<String, dynamic> _$PrivacyToJson(Privacy instance) => <String, dynamic>{
  'show_avatar': instance.showAvatar,
  'show_bio': instance.showBio,
  'show_school': instance.showSchool,
};
