// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_term_course_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateTermCourseBody _$CreateTermCourseBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'category_id',
      'course_id',
      'department_id',
      'external_ref',
      'nature_id',
      'reason',
      'status',
    ],
    requiredKeys: const ['course_id'],
    disallowNullValues: const [
      'category_id',
      'course_id',
      'department_id',
      'external_ref',
      'nature_id',
      'reason',
      'status',
    ],
  );
  return CreateTermCourseBody(
    categoryId: json['category_id'] as String?,
    courseId: json['course_id'] as String,
    departmentId: json['department_id'] as String?,
    externalRef: json['external_ref'] as String?,
    natureId: json['nature_id'] as String?,
    reason: json['reason'] as String?,
    status: CreateTermCourseBody._presentValue(json, 'status') == null
        ? CreateTermCourseBodyStatus.active
        : CreateTermCourseBody._read_status(
            CreateTermCourseBody._presentValue(json, 'status') as Object,
          ),
  );
}

Map<String, dynamic> _$CreateTermCourseBodyToJson(
  CreateTermCourseBody instance,
) => <String, dynamic>{
  'category_id': ?instance.categoryId,
  'course_id': instance.courseId,
  'department_id': ?instance.departmentId,
  'external_ref': ?instance.externalRef,
  'nature_id': ?instance.natureId,
  'reason': ?instance.reason,
  'status': ?CreateTermCourseBody._write_status(instance.status),
};
