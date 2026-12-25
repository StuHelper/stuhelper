// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'class_teacher.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ClassTeacher _$ClassTeacherFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'name', 'role', 'short_code', 'title'],
    requiredKeys: const ['id', 'name', 'role', 'short_code'],
    disallowNullValues: const ['id', 'name', 'role', 'short_code', 'title'],
  );
  return ClassTeacher(
    id: json['id'] as String,
    name: json['name'] as String,
    role: ClassTeacher._read_role(json['role']),
    shortCode: json['short_code'] as String,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$ClassTeacherToJson(ClassTeacher instance) =>
    <String, dynamic>{
      'id': instance.id,
      'name': instance.name,
      'role': ?ClassTeacher._write_role(instance.role),
      'short_code': instance.shortCode,
      'title': ?instance.title,
    };
