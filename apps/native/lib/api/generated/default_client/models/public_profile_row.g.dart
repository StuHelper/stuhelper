// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'public_profile_row.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PublicProfileRow _$PublicProfileRowFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'avatar_url',
      'badge',
      'bio',
      'department',
      'display_name',
      'grade',
      'preferred_school',
      'show_badge',
      'show_department',
      'show_grade',
      'show_resources',
      'show_reviews',
      'username',
    ],
    requiredKeys: const [
      'avatar_url',
      'bio',
      'display_name',
      'preferred_school',
      'show_badge',
      'show_department',
      'show_grade',
      'show_resources',
      'show_reviews',
      'username',
    ],
    disallowNullValues: const [
      'avatar_url',
      'badge',
      'bio',
      'department',
      'display_name',
      'grade',
      'preferred_school',
      'show_badge',
      'show_department',
      'show_grade',
      'show_resources',
      'show_reviews',
      'username',
    ],
  );
  return PublicProfileRow(
    avatarUrl: json['avatar_url'] as String,
    badge: json['badge'] as String?,
    bio: json['bio'] as String,
    department: json['department'] as String?,
    displayName: json['display_name'] as String,
    grade: json['grade'] as String?,
    preferredSchool: json['preferred_school'] as String,
    showBadge: json['show_badge'] as bool,
    showDepartment: json['show_department'] as bool,
    showGrade: json['show_grade'] as bool,
    showResources: json['show_resources'] as bool,
    showReviews: json['show_reviews'] as bool,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$PublicProfileRowToJson(PublicProfileRow instance) =>
    <String, dynamic>{
      'avatar_url': instance.avatarUrl,
      'badge': ?instance.badge,
      'bio': instance.bio,
      'department': ?instance.department,
      'display_name': instance.displayName,
      'grade': ?instance.grade,
      'preferred_school': instance.preferredSchool,
      'show_badge': instance.showBadge,
      'show_department': instance.showDepartment,
      'show_grade': instance.showGrade,
      'show_resources': instance.showResources,
      'show_reviews': instance.showReviews,
      'username': instance.username,
    };
