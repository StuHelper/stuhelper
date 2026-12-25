// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_manual_enrollment_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateManualEnrollmentBody _$CreateManualEnrollmentBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'class_id',
      'course_id',
      'school',
      'teacher_ids',
      'term_id',
    ],
    requiredKeys: const ['course_id', 'school', 'term_id'],
    disallowNullValues: const ['class_id', 'course_id', 'school', 'term_id'],
  );
  return CreateManualEnrollmentBody(
    classId: json['class_id'] as String?,
    courseId: json['course_id'] as String,
    school: json['school'] as String,
    teacherIds: (json['teacher_ids'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    termId: json['term_id'] as String,
  );
}

Map<String, dynamic> _$CreateManualEnrollmentBodyToJson(
  CreateManualEnrollmentBody instance,
) => <String, dynamic>{
  'class_id': ?instance.classId,
  'course_id': instance.courseId,
  'school': instance.school,
  'teacher_ids': ?instance.teacherIds,
  'term_id': instance.termId,
};
