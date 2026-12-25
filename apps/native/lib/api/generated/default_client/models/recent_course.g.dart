// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'recent_course.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RecentCourse _$RecentCourseFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'course_code',
      'course_id',
      'credits',
      'department',
      'english_name',
      'name',
      'school',
      'short_code',
      'visited_at',
    ],
    requiredKeys: const [
      'course_code',
      'course_id',
      'department',
      'english_name',
      'name',
      'school',
      'short_code',
      'visited_at',
    ],
    disallowNullValues: const [
      'course_code',
      'course_id',
      'credits',
      'department',
      'english_name',
      'name',
      'school',
      'short_code',
      'visited_at',
    ],
  );
  return RecentCourse(
    courseCode: json['course_code'] as String,
    courseId: json['course_id'] as String,
    credits: json['credits'] as num?,
    department: json['department'] as String,
    englishName: json['english_name'] as String,
    name: json['name'] as String,
    school: json['school'] as String,
    shortCode: json['short_code'] as String,
    visitedAt: RecentCourse._read_visitedAt(json['visited_at']),
  );
}

Map<String, dynamic> _$RecentCourseToJson(RecentCourse instance) =>
    <String, dynamic>{
      'course_code': instance.courseCode,
      'course_id': instance.courseId,
      'credits': ?instance.credits,
      'department': instance.department,
      'english_name': instance.englishName,
      'name': instance.name,
      'school': instance.school,
      'short_code': instance.shortCode,
      'visited_at': ?RecentCourse._write_visitedAt(instance.visitedAt),
    };
