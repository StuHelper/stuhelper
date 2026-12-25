// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_course_class_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateCourseClassBody _$UpdateCourseClassBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus_id',
      'capacity',
      'class_code',
      'expected_revision',
      'external_ref',
      'name',
      'reason',
      'status',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'campus_id',
      'capacity',
      'class_code',
      'expected_revision',
      'external_ref',
      'name',
      'reason',
      'status',
    ],
  );
  return UpdateCourseClassBody(
    campusId: json['campus_id'] as String?,
    capacity: UpdateCourseClassBody._read_capacity(json['capacity']),
    classCode: json['class_code'] as String?,
    expectedRevision: UpdateCourseClassBody._read_expectedRevision(
      json['expected_revision'],
    ),
    externalRef: json['external_ref'] as String?,
    name: json['name'] as String?,
    reason: json['reason'] as String?,
    status: UpdateCourseClassBody._read_status(json['status']),
  );
}

Map<String, dynamic> _$UpdateCourseClassBodyToJson(
  UpdateCourseClassBody instance,
) => <String, dynamic>{
  'campus_id': ?instance.campusId,
  'capacity': ?UpdateCourseClassBody._write_capacity(instance.capacity),
  'class_code': ?instance.classCode,
  'expected_revision': ?UpdateCourseClassBody._write_expectedRevision(
    instance.expectedRevision,
  ),
  'external_ref': ?instance.externalRef,
  'name': ?instance.name,
  'reason': ?instance.reason,
  'status': ?UpdateCourseClassBody._write_status(instance.status),
};
