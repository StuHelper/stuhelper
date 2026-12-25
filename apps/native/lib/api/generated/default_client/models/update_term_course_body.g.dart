// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_term_course_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateTermCourseBody _$UpdateTermCourseBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'category_id',
      'department_id',
      'expected_revision',
      'external_ref',
      'nature_id',
      'reason',
      'status',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'category_id',
      'department_id',
      'expected_revision',
      'external_ref',
      'nature_id',
      'reason',
      'status',
    ],
  );
  return UpdateTermCourseBody(
    categoryId: json['category_id'] as String?,
    departmentId: json['department_id'] as String?,
    expectedRevision: UpdateTermCourseBody._read_expectedRevision(
      json['expected_revision'],
    ),
    externalRef: json['external_ref'] as String?,
    natureId: json['nature_id'] as String?,
    reason: json['reason'] as String?,
    status: UpdateTermCourseBody._read_status(json['status']),
  );
}

Map<String, dynamic> _$UpdateTermCourseBodyToJson(
  UpdateTermCourseBody instance,
) => <String, dynamic>{
  'category_id': ?instance.categoryId,
  'department_id': ?instance.departmentId,
  'expected_revision': ?UpdateTermCourseBody._write_expectedRevision(
    instance.expectedRevision,
  ),
  'external_ref': ?instance.externalRef,
  'nature_id': ?instance.natureId,
  'reason': ?instance.reason,
  'status': ?UpdateTermCourseBody._write_status(instance.status),
};
