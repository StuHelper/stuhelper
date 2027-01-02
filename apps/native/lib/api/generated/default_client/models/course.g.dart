// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'course.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Course _$CourseFromJson(Map<String, dynamic> json) {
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
      'revision',
      'short_code',
      'status',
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
      'revision',
      'short_code',
      'status',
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
      'revision',
      'short_code',
      'status',
      'updated_at',
    ],
  );
  return Course(
    aliases: (json['aliases'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    campusId: json['campus_id'] as String?,
    canonicalId: json['canonical_id'] as String?,
    categoryId: json['category_id'] as String?,
    courseCode: json['course_code'] as String,
    courseKind: json['course_kind'] as String?,
    createdAt: Course._read_createdAt(json['created_at']),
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
    revision: Course._read_revision(json['revision']),
    shortCode: json['short_code'] as String,
    status: json['status'] as String,
    updatedAt: Course._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$CourseToJson(Course instance) => <String, dynamic>{
  'aliases': instance.aliases,
  'campus_id': instance.campusId,
  'canonical_id': instance.canonicalId,
  'category_id': instance.categoryId,
  'course_code': instance.courseCode,
  'course_kind': ?instance.courseKind,
  'created_at': ?Course._write_createdAt(instance.createdAt),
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
  'revision': ?Course._write_revision(instance.revision),
  'short_code': instance.shortCode,
  'status': instance.status,
  'updated_at': ?Course._write_updatedAt(instance.updatedAt),
};
