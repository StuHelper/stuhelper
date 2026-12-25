// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'privacy.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Privacy _$PrivacyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'show_avatar',
      'show_badge',
      'show_bio',
      'show_department',
      'show_grade',
      'show_resources',
      'show_reviews',
      'show_school',
    ],
    requiredKeys: const [
      'show_avatar',
      'show_badge',
      'show_bio',
      'show_department',
      'show_grade',
      'show_resources',
      'show_reviews',
      'show_school',
    ],
    disallowNullValues: const [
      'show_avatar',
      'show_badge',
      'show_bio',
      'show_department',
      'show_grade',
      'show_resources',
      'show_reviews',
      'show_school',
    ],
  );
  return Privacy(
    showAvatar: json['show_avatar'] as bool,
    showBadge: json['show_badge'] as bool,
    showBio: json['show_bio'] as bool,
    showDepartment: json['show_department'] as bool,
    showGrade: json['show_grade'] as bool,
    showResources: json['show_resources'] as bool,
    showReviews: json['show_reviews'] as bool,
    showSchool: json['show_school'] as bool,
  );
}

Map<String, dynamic> _$PrivacyToJson(Privacy instance) => <String, dynamic>{
  'show_avatar': instance.showAvatar,
  'show_badge': instance.showBadge,
  'show_bio': instance.showBio,
  'show_department': instance.showDepartment,
  'show_grade': instance.showGrade,
  'show_resources': instance.showResources,
  'show_reviews': instance.showReviews,
  'show_school': instance.showSchool,
};
