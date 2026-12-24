// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_detail.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherDetail _$TeacherDetailFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'courses',
      'department',
      'redirected_from',
      'school',
      'teacher',
    ],
    requiredKeys: const ['courses', 'school', 'teacher'],
    disallowNullValues: const [
      'campus',
      'courses',
      'department',
      'redirected_from',
      'school',
      'teacher',
    ],
  );
  return TeacherDetail(
    campus: json['campus'] == null
        ? null
        : CampusRef.fromJson(json['campus'] as Map<String, dynamic>),
    courses: (json['courses'] as List<dynamic>)
        .map((e) => Course.fromJson(e as Map<String, dynamic>))
        .toList(),
    department: json['department'] == null
        ? null
        : NamedRef.fromJson(json['department'] as Map<String, dynamic>),
    redirectedFrom: json['redirected_from'] as String?,
    school: School.fromJson(json['school'] as Map<String, dynamic>),
    teacher: Teacher.fromJson(json['teacher'] as Map<String, dynamic>),
  );
}

Map<String, dynamic> _$TeacherDetailToJson(TeacherDetail instance) =>
    <String, dynamic>{
      'campus': ?instance.campus?.toJson(),
      'courses': instance.courses.map((e) => e.toJson()).toList(),
      'department': ?instance.department?.toJson(),
      'redirected_from': ?instance.redirectedFrom,
      'school': instance.school.toJson(),
      'teacher': instance.teacher.toJson(),
    };
