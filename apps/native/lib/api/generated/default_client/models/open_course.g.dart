// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'open_course.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OpenCourse _$OpenCourseFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'course_code',
      'credits',
      'department',
      'english_name',
      'id',
      'name',
      'short_code',
    ],
    requiredKeys: const [
      'campus',
      'course_code',
      'credits',
      'department',
      'english_name',
      'id',
      'name',
      'short_code',
    ],
    disallowNullValues: const [
      'campus',
      'course_code',
      'credits',
      'department',
      'english_name',
      'id',
      'name',
      'short_code',
    ],
  );
  return OpenCourse(
    campus: json['campus'] as String,
    courseCode: json['course_code'] as String,
    credits: json['credits'] as String,
    department: json['department'] as String,
    englishName: json['english_name'] as String,
    id: json['id'] as String,
    name: json['name'] as String,
    shortCode: json['short_code'] as String,
  );
}

Map<String, dynamic> _$OpenCourseToJson(OpenCourse instance) =>
    <String, dynamic>{
      'campus': instance.campus,
      'course_code': instance.courseCode,
      'credits': instance.credits,
      'department': instance.department,
      'english_name': instance.englishName,
      'id': instance.id,
      'name': instance.name,
      'short_code': instance.shortCode,
    };
