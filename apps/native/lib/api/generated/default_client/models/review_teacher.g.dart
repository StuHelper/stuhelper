// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_teacher.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewTeacher _$ReviewTeacherFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'name', 'short_code'],
    requiredKeys: const ['id', 'name', 'short_code'],
    disallowNullValues: const ['id', 'name', 'short_code'],
  );
  return ReviewTeacher(
    id: json['id'] as String,
    name: json['name'] as String,
    shortCode: json['short_code'] as String,
  );
}

Map<String, dynamic> _$ReviewTeacherToJson(ReviewTeacher instance) =>
    <String, dynamic>{
      'id': instance.id,
      'name': instance.name,
      'short_code': instance.shortCode,
    };
