// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'open_teacher.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OpenTeacher _$OpenTeacherFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'department',
      'id',
      'name',
      'short_code',
      'title',
    ],
    requiredKeys: const [
      'campus',
      'department',
      'id',
      'name',
      'short_code',
      'title',
    ],
    disallowNullValues: const [
      'campus',
      'department',
      'id',
      'name',
      'short_code',
      'title',
    ],
  );
  return OpenTeacher(
    campus: json['campus'] as String,
    department: json['department'] as String,
    id: json['id'] as String,
    name: json['name'] as String,
    shortCode: json['short_code'] as String,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$OpenTeacherToJson(OpenTeacher instance) =>
    <String, dynamic>{
      'campus': instance.campus,
      'department': instance.department,
      'id': instance.id,
      'name': instance.name,
      'short_code': instance.shortCode,
      'title': instance.title,
    };
