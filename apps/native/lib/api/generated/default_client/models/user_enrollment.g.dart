// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'user_enrollment.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UserEnrollment _$UserEnrollmentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'class_code',
      'class_id',
      'class_name',
      'course_code',
      'course_id',
      'course_name',
      'course_short_code',
      'created_at',
      'external_ref',
      'fetched_at',
      'id',
      'school',
      'school_id',
      'source',
      'teacher_ids',
      'teachers',
      'term_id',
      'term_name',
      'updated_at',
    ],
    requiredKeys: const [
      'class_code',
      'class_name',
      'course_code',
      'course_id',
      'course_name',
      'course_short_code',
      'created_at',
      'external_ref',
      'id',
      'school',
      'school_id',
      'source',
      'teacher_ids',
      'teachers',
      'term_id',
      'term_name',
      'updated_at',
    ],
    disallowNullValues: const [
      'class_code',
      'class_id',
      'class_name',
      'course_code',
      'course_id',
      'course_name',
      'course_short_code',
      'created_at',
      'external_ref',
      'fetched_at',
      'id',
      'school',
      'school_id',
      'source',
      'teacher_ids',
      'teachers',
      'term_id',
      'term_name',
      'updated_at',
    ],
  );
  return UserEnrollment(
    classCode: json['class_code'] as String,
    classId: json['class_id'] as String?,
    className: json['class_name'] as String,
    courseCode: json['course_code'] as String,
    courseId: json['course_id'] as String,
    courseName: json['course_name'] as String,
    courseShortCode: json['course_short_code'] as String,
    createdAt: UserEnrollment._read_createdAt(json['created_at']),
    externalRef: json['external_ref'] as String,
    fetchedAt: UserEnrollment._read_fetchedAt(json['fetched_at']),
    id: json['id'] as String,
    school: json['school'] as String,
    schoolId: json['school_id'] as String,
    source: UserEnrollment._read_source(json['source']),
    teacherIds: (json['teacher_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    teachers: (json['teachers'] as List<dynamic>)
        .map((e) => TeacherRef.fromJson(e as Map<String, dynamic>))
        .toList(),
    termId: json['term_id'] as String,
    termName: json['term_name'] as String,
    updatedAt: UserEnrollment._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$UserEnrollmentToJson(UserEnrollment instance) =>
    <String, dynamic>{
      'class_code': instance.classCode,
      'class_id': ?instance.classId,
      'class_name': instance.className,
      'course_code': instance.courseCode,
      'course_id': instance.courseId,
      'course_name': instance.courseName,
      'course_short_code': instance.courseShortCode,
      'created_at': ?UserEnrollment._write_createdAt(instance.createdAt),
      'external_ref': instance.externalRef,
      'fetched_at': ?UserEnrollment._write_fetchedAt(instance.fetchedAt),
      'id': instance.id,
      'school': instance.school,
      'school_id': instance.schoolId,
      'source': ?UserEnrollment._write_source(instance.source),
      'teacher_ids': instance.teacherIds,
      'teachers': instance.teachers.map((e) => e.toJson()).toList(),
      'term_id': instance.termId,
      'term_name': instance.termName,
      'updated_at': ?UserEnrollment._write_updatedAt(instance.updatedAt),
    };
