// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'course_class.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CourseClass _$CourseClassFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus_id',
      'campus_name',
      'capacity',
      'class_code',
      'external_ref',
      'id',
      'name',
      'revision',
      'schedules',
      'status',
      'teachers',
      'term_course_id',
    ],
    requiredKeys: const [
      'class_code',
      'external_ref',
      'id',
      'name',
      'revision',
      'schedules',
      'status',
      'teachers',
      'term_course_id',
    ],
    disallowNullValues: const [
      'campus_id',
      'campus_name',
      'capacity',
      'class_code',
      'external_ref',
      'id',
      'name',
      'revision',
      'schedules',
      'status',
      'teachers',
      'term_course_id',
    ],
  );
  return CourseClass(
    campusId: json['campus_id'] as String?,
    campusName: json['campus_name'] as String?,
    capacity: CourseClass._read_capacity(json['capacity']),
    classCode: json['class_code'] as String,
    externalRef: json['external_ref'] as String,
    id: json['id'] as String,
    name: json['name'] as String,
    revision: CourseClass._read_revision(json['revision']),
    schedules: (json['schedules'] as List<dynamic>)
        .map((e) => ClassSchedule.fromJson(e as Map<String, dynamic>))
        .toList(),
    status: CourseClass._read_status(json['status']),
    teachers: (json['teachers'] as List<dynamic>)
        .map((e) => ClassTeacher.fromJson(e as Map<String, dynamic>))
        .toList(),
    termCourseId: json['term_course_id'] as String,
  );
}

Map<String, dynamic> _$CourseClassToJson(CourseClass instance) =>
    <String, dynamic>{
      'campus_id': ?instance.campusId,
      'campus_name': ?instance.campusName,
      'capacity': ?CourseClass._write_capacity(instance.capacity),
      'class_code': instance.classCode,
      'external_ref': instance.externalRef,
      'id': instance.id,
      'name': instance.name,
      'revision': ?CourseClass._write_revision(instance.revision),
      'schedules': instance.schedules.map((e) => e.toJson()).toList(),
      'status': ?CourseClass._write_status(instance.status),
      'teachers': instance.teachers.map((e) => e.toJson()).toList(),
      'term_course_id': instance.termCourseId,
    };
