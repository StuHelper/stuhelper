// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'term_offering.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TermOffering _$TermOfferingFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'category_id',
      'classes',
      'course_code',
      'course_id',
      'course_name',
      'course_short_code',
      'department_id',
      'external_ref',
      'id',
      'nature_id',
      'revision',
      'school_id',
      'status',
      'term_code',
      'term_ends_on',
      'term_id',
      'term_name',
      'term_starts_on',
    ],
    requiredKeys: const [
      'classes',
      'course_id',
      'external_ref',
      'id',
      'revision',
      'school_id',
      'status',
      'term_code',
      'term_ends_on',
      'term_id',
      'term_name',
      'term_starts_on',
    ],
    disallowNullValues: const [
      'category_id',
      'classes',
      'course_code',
      'course_id',
      'course_name',
      'course_short_code',
      'department_id',
      'external_ref',
      'id',
      'nature_id',
      'revision',
      'school_id',
      'status',
      'term_code',
      'term_ends_on',
      'term_id',
      'term_name',
      'term_starts_on',
    ],
  );
  return TermOffering(
    categoryId: json['category_id'] as String?,
    classes: (json['classes'] as List<dynamic>)
        .map((e) => CourseClass.fromJson(e as Map<String, dynamic>))
        .toList(),
    courseCode: json['course_code'] as String?,
    courseId: json['course_id'] as String,
    courseName: json['course_name'] as String?,
    courseShortCode: json['course_short_code'] as String?,
    departmentId: json['department_id'] as String?,
    externalRef: json['external_ref'] as String,
    id: json['id'] as String,
    natureId: json['nature_id'] as String?,
    revision: TermOffering._read_revision(json['revision']),
    schoolId: json['school_id'] as String,
    status: TermOffering._read_status(json['status']),
    termCode: json['term_code'] as String,
    termEndsOn: json['term_ends_on'] as String,
    termId: json['term_id'] as String,
    termName: json['term_name'] as String,
    termStartsOn: json['term_starts_on'] as String,
  );
}

Map<String, dynamic> _$TermOfferingToJson(TermOffering instance) =>
    <String, dynamic>{
      'category_id': ?instance.categoryId,
      'classes': instance.classes.map((e) => e.toJson()).toList(),
      'course_code': ?instance.courseCode,
      'course_id': instance.courseId,
      'course_name': ?instance.courseName,
      'course_short_code': ?instance.courseShortCode,
      'department_id': ?instance.departmentId,
      'external_ref': instance.externalRef,
      'id': instance.id,
      'nature_id': ?instance.natureId,
      'revision': ?TermOffering._write_revision(instance.revision),
      'school_id': instance.schoolId,
      'status': ?TermOffering._write_status(instance.status),
      'term_code': instance.termCode,
      'term_ends_on': instance.termEndsOn,
      'term_id': instance.termId,
      'term_name': instance.termName,
      'term_starts_on': instance.termStartsOn,
    };
