// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherItem _$TeacherItemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'aliases',
      'avatar_url',
      'bio',
      'campus_id',
      'canonical_id',
      'course_count',
      'created_at',
      'department_id',
      'homepage_photo_url',
      'homepage_url',
      'id',
      'name',
      'recommendation',
      'review_count',
      'revision',
      'short_code',
      'status',
      'title',
      'updated_at',
    ],
    requiredKeys: const [
      'aliases',
      'avatar_url',
      'bio',
      'campus_id',
      'canonical_id',
      'course_count',
      'created_at',
      'department_id',
      'homepage_url',
      'id',
      'name',
      'recommendation',
      'review_count',
      'revision',
      'short_code',
      'status',
      'title',
      'updated_at',
    ],
    disallowNullValues: const [
      'aliases',
      'avatar_url',
      'bio',
      'course_count',
      'created_at',
      'homepage_photo_url',
      'homepage_url',
      'id',
      'name',
      'recommendation',
      'review_count',
      'revision',
      'short_code',
      'status',
      'title',
      'updated_at',
    ],
  );
  return TeacherItem(
    aliases: (json['aliases'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    avatarUrl: json['avatar_url'] as String,
    bio: json['bio'] as String,
    campusId: json['campus_id'] as String?,
    canonicalId: json['canonical_id'] as String?,
    courseCount: TeacherItem._read_courseCount(json['course_count']),
    createdAt: TeacherItem._read_createdAt(json['created_at']),
    departmentId: json['department_id'] as String?,
    homepagePhotoUrl: json['homepage_photo_url'] as String?,
    homepageUrl: json['homepage_url'] as String,
    id: json['id'] as String,
    name: json['name'] as String,
    recommendation: TeacherItem._read_recommendation(json['recommendation']),
    reviewCount: TeacherItem._read_reviewCount(json['review_count']),
    revision: TeacherItem._read_revision(json['revision']),
    shortCode: json['short_code'] as String,
    status: json['status'] as String,
    title: json['title'] as String,
    updatedAt: TeacherItem._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$TeacherItemToJson(
  TeacherItem instance,
) => <String, dynamic>{
  'aliases': instance.aliases,
  'avatar_url': instance.avatarUrl,
  'bio': instance.bio,
  'campus_id': instance.campusId,
  'canonical_id': instance.canonicalId,
  'course_count': ?TeacherItem._write_courseCount(instance.courseCount),
  'created_at': ?TeacherItem._write_createdAt(instance.createdAt),
  'department_id': instance.departmentId,
  'homepage_photo_url': ?instance.homepagePhotoUrl,
  'homepage_url': instance.homepageUrl,
  'id': instance.id,
  'name': instance.name,
  'recommendation': ?TeacherItem._write_recommendation(instance.recommendation),
  'review_count': ?TeacherItem._write_reviewCount(instance.reviewCount),
  'revision': ?TeacherItem._write_revision(instance.revision),
  'short_code': instance.shortCode,
  'status': instance.status,
  'title': instance.title,
  'updated_at': ?TeacherItem._write_updatedAt(instance.updatedAt),
};
