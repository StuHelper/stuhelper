// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'course_detail.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CourseDetail _$CourseDetailFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'category',
      'course',
      'department',
      'nature',
      'redirected_from',
      'school',
      'teachers',
    ],
    requiredKeys: const ['course', 'school', 'teachers'],
    disallowNullValues: const [
      'campus',
      'category',
      'course',
      'department',
      'nature',
      'redirected_from',
      'school',
      'teachers',
    ],
  );
  return CourseDetail(
    campus: json['campus'] == null
        ? null
        : CampusRef.fromJson(json['campus'] as Map<String, dynamic>),
    category: json['category'] == null
        ? null
        : NamedRef.fromJson(json['category'] as Map<String, dynamic>),
    course: Course.fromJson(json['course'] as Map<String, dynamic>),
    department: json['department'] == null
        ? null
        : NamedRef.fromJson(json['department'] as Map<String, dynamic>),
    nature: json['nature'] == null
        ? null
        : NamedRef.fromJson(json['nature'] as Map<String, dynamic>),
    redirectedFrom: json['redirected_from'] as String?,
    school: School.fromJson(json['school'] as Map<String, dynamic>),
    teachers: (json['teachers'] as List<dynamic>)
        .map((e) => Teacher.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$CourseDetailToJson(CourseDetail instance) =>
    <String, dynamic>{
      'campus': ?instance.campus?.toJson(),
      'category': ?instance.category?.toJson(),
      'course': instance.course.toJson(),
      'department': ?instance.department?.toJson(),
      'nature': ?instance.nature?.toJson(),
      'redirected_from': ?instance.redirectedFrom,
      'school': instance.school.toJson(),
      'teachers': instance.teachers.map((e) => e.toJson()).toList(),
    };
