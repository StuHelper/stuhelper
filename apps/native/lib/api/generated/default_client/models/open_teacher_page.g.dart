// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'open_teacher_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OpenTeacherPage _$OpenTeacherPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return OpenTeacherPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => OpenTeacher.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$OpenTeacherPageToJson(OpenTeacherPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
