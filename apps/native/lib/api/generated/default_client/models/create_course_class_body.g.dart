// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_course_class_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateCourseClassBody _$CreateCourseClassBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'assignments',
      'campus_id',
      'capacity',
      'class_code',
      'external_ref',
      'name',
      'reason',
      'schedules',
      'status',
    ],
    requiredKeys: const ['name'],
    disallowNullValues: const [
      'campus_id',
      'capacity',
      'class_code',
      'external_ref',
      'name',
      'reason',
      'status',
    ],
  );
  return CreateCourseClassBody(
    assignments: (json['assignments'] as List<dynamic>?)
        ?.map((e) => ClassAssignmentInput.fromJson(e as Map<String, dynamic>))
        .toList(),
    campusId: json['campus_id'] as String?,
    capacity: CreateCourseClassBody._read_capacity(json['capacity']),
    classCode: json['class_code'] as String?,
    externalRef: json['external_ref'] as String?,
    name: json['name'] as String,
    reason: json['reason'] as String?,
    schedules: (json['schedules'] as List<dynamic>?)
        ?.map((e) => ClassScheduleInput.fromJson(e as Map<String, dynamic>))
        .toList(),
    status: CreateCourseClassBody._presentValue(json, 'status') == null
        ? CreateCourseClassBodyStatus.active
        : CreateCourseClassBody._read_status(
            CreateCourseClassBody._presentValue(json, 'status') as Object,
          ),
  );
}

Map<String, dynamic> _$CreateCourseClassBodyToJson(
  CreateCourseClassBody instance,
) => <String, dynamic>{
  'assignments': ?instance.assignments?.map((e) => e.toJson()).toList(),
  'campus_id': ?instance.campusId,
  'capacity': ?CreateCourseClassBody._write_capacity(instance.capacity),
  'class_code': ?instance.classCode,
  'external_ref': ?instance.externalRef,
  'name': instance.name,
  'reason': ?instance.reason,
  'schedules': ?instance.schedules?.map((e) => e.toJson()).toList(),
  'status': ?CreateCourseClassBody._write_status(instance.status),
};
