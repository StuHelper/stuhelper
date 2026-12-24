// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'open_course_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OpenCoursePage _$OpenCoursePageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return OpenCoursePage(
    items: (json['items'] as List<dynamic>)
        .map((e) => OpenCourse.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$OpenCoursePageToJson(OpenCoursePage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
