// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'resource_course.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ResourceCourse _$ResourceCourseFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['course_code', 'id', 'name', 'short_code'],
    requiredKeys: const ['course_code', 'id', 'name', 'short_code'],
    disallowNullValues: const ['course_code', 'id', 'name', 'short_code'],
  );
  return ResourceCourse(
    courseCode: json['course_code'] as String,
    id: json['id'] as String,
    name: json['name'] as String,
    shortCode: json['short_code'] as String,
  );
}

Map<String, dynamic> _$ResourceCourseToJson(ResourceCourse instance) =>
    <String, dynamic>{
      'course_code': instance.courseCode,
      'id': instance.id,
      'name': instance.name,
      'short_code': instance.shortCode,
    };
