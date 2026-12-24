// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'patch_course.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PatchCourse _$PatchCourseFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'aliases',
      'campus_id',
      'category_id',
      'course_code',
      'credits',
      'department_id',
      'description',
      'english_name',
      'former_codes',
      'former_names',
      'hours',
      'name',
      'nature_id',
      'reason',
      'revision',
      'status',
      'teacher_ids',
    ],
    requiredKeys: const ['revision'],
    disallowNullValues: const [
      'aliases',
      'course_code',
      'description',
      'english_name',
      'former_codes',
      'former_names',
      'name',
      'reason',
      'revision',
      'status',
      'teacher_ids',
    ],
  );
  return PatchCourse(
    aliases: (json['aliases'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    campusId: json['campus_id'] as String?,
    categoryId: json['category_id'] as String?,
    courseCode: json['course_code'] as String?,
    credits: json['credits'] as num?,
    departmentId: json['department_id'] as String?,
    description: json['description'] as String?,
    englishName: json['english_name'] as String?,
    formerCodes: (json['former_codes'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    formerNames: (json['former_names'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    hours: json['hours'] as num?,
    name: json['name'] as String?,
    natureId: json['nature_id'] as String?,
    reason: json['reason'] as String?,
    revision: PatchCourse._read_revision(json['revision']),
    status: PatchCourse._read_status(json['status']),
    teacherIds: (json['teacher_ids'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
  );
}

Map<String, dynamic> _$PatchCourseToJson(PatchCourse instance) =>
    <String, dynamic>{
      'aliases': ?instance.aliases,
      'campus_id': ?instance.campusId,
      'category_id': ?instance.categoryId,
      'course_code': ?instance.courseCode,
      'credits': ?instance.credits,
      'department_id': ?instance.departmentId,
      'description': ?instance.description,
      'english_name': ?instance.englishName,
      'former_codes': ?instance.formerCodes,
      'former_names': ?instance.formerNames,
      'hours': ?instance.hours,
      'name': ?instance.name,
      'nature_id': ?instance.natureId,
      'reason': ?instance.reason,
      'revision': ?PatchCourse._write_revision(instance.revision),
      'status': ?PatchCourse._write_status(instance.status),
      'teacher_ids': ?instance.teacherIds,
    };
