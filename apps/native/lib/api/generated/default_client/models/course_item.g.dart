// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'course_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CourseItem _$CourseItemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'aliases',
      'campus_id',
      'canonical_id',
      'category_id',
      'course_code',
      'course_kind',
      'created_at',
      'credits',
      'department_id',
      'description',
      'english_name',
      'former_codes',
      'former_names',
      'hours',
      'id',
      'localized_names',
      'name',
      'nature_id',
      'recommendation',
      'review_count',
      'revision',
      'short_code',
      'status',
      'teacher_ids',
      'teachers',
      'updated_at',
    ],
    requiredKeys: const [
      'aliases',
      'campus_id',
      'canonical_id',
      'category_id',
      'course_code',
      'created_at',
      'credits',
      'department_id',
      'description',
      'english_name',
      'former_codes',
      'former_names',
      'hours',
      'id',
      'name',
      'nature_id',
      'recommendation',
      'review_count',
      'revision',
      'short_code',
      'status',
      'teacher_ids',
      'teachers',
      'updated_at',
    ],
    disallowNullValues: const [
      'aliases',
      'course_code',
      'course_kind',
      'created_at',
      'description',
      'english_name',
      'former_codes',
      'former_names',
      'id',
      'localized_names',
      'name',
      'recommendation',
      'review_count',
      'revision',
      'short_code',
      'status',
      'teacher_ids',
      'teachers',
      'updated_at',
    ],
  );
  return CourseItem(
    aliases: (json['aliases'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    campusId: json['campus_id'] as String?,
    canonicalId: json['canonical_id'] as String?,
    categoryId: json['category_id'] as String?,
    courseCode: json['course_code'] as String,
    courseKind: json['course_kind'] as String?,
    createdAt: CourseItem._read_createdAt(json['created_at']),
    credits: json['credits'] as num?,
    departmentId: json['department_id'] as String?,
    description: json['description'] as String,
    englishName: json['english_name'] as String,
    formerCodes: (json['former_codes'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    formerNames: (json['former_names'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    hours: json['hours'] as num?,
    id: json['id'] as String,
    localizedNames: (json['localized_names'] as Map<String, dynamic>?)?.map(
      (k, e) => MapEntry(k, e as String),
    ),
    name: json['name'] as String,
    natureId: json['nature_id'] as String?,
    recommendation: CourseItem._read_recommendation(json['recommendation']),
    reviewCount: CourseItem._read_reviewCount(json['review_count']),
    revision: CourseItem._read_revision(json['revision']),
    shortCode: json['short_code'] as String,
    status: json['status'] as String,
    teacherIds: (json['teacher_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    teachers: (json['teachers'] as List<dynamic>)
        .map((e) => TeacherRef.fromJson(e as Map<String, dynamic>))
        .toList(),
    updatedAt: CourseItem._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$CourseItemToJson(
  CourseItem instance,
) => <String, dynamic>{
  'aliases': instance.aliases,
  'campus_id': instance.campusId,
  'canonical_id': instance.canonicalId,
  'category_id': instance.categoryId,
  'course_code': instance.courseCode,
  'course_kind': ?instance.courseKind,
  'created_at': ?CourseItem._write_createdAt(instance.createdAt),
  'credits': instance.credits,
  'department_id': instance.departmentId,
  'description': instance.description,
  'english_name': instance.englishName,
  'former_codes': instance.formerCodes,
  'former_names': instance.formerNames,
  'hours': instance.hours,
  'id': instance.id,
  'localized_names': ?instance.localizedNames,
  'name': instance.name,
  'nature_id': instance.natureId,
  'recommendation': ?CourseItem._write_recommendation(instance.recommendation),
  'review_count': ?CourseItem._write_reviewCount(instance.reviewCount),
  'revision': ?CourseItem._write_revision(instance.revision),
  'short_code': instance.shortCode,
  'status': instance.status,
  'teacher_ids': instance.teacherIds,
  'teachers': instance.teachers.map((e) => e.toJson()).toList(),
  'updated_at': ?CourseItem._write_updatedAt(instance.updatedAt),
};
