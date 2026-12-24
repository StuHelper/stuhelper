// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_ref.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherRef _$TeacherRefFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'name', 'short_code', 'title'],
    requiredKeys: const ['id', 'name', 'short_code'],
    disallowNullValues: const ['id', 'name', 'short_code', 'title'],
  );
  return TeacherRef(
    id: json['id'] as String,
    name: json['name'] as String,
    shortCode: json['short_code'] as String,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$TeacherRefToJson(TeacherRef instance) =>
    <String, dynamic>{
      'id': instance.id,
      'name': instance.name,
      'short_code': instance.shortCode,
      'title': ?instance.title,
    };
