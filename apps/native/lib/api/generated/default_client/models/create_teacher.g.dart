// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_teacher.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateTeacher _$CreateTeacherFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'aliases',
      'avatar_url',
      'bio',
      'campus_id',
      'department_id',
      'homepage_url',
      'name',
      'reason',
      'status',
      'title',
    ],
    requiredKeys: const ['name'],
    disallowNullValues: const [
      'aliases',
      'avatar_url',
      'bio',
      'homepage_url',
      'name',
      'reason',
      'status',
      'title',
    ],
  );
  return CreateTeacher(
    aliases: (json['aliases'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    avatarUrl: json['avatar_url'] as String?,
    bio: json['bio'] as String?,
    campusId: json['campus_id'] as String?,
    departmentId: json['department_id'] as String?,
    homepageUrl: json['homepage_url'] as String?,
    name: json['name'] as String,
    reason: json['reason'] as String?,
    status: CreateTeacher._presentValue(json, 'status') == null
        ? CreateTeacherStatus.active
        : CreateTeacher._read_status(
            CreateTeacher._presentValue(json, 'status') as Object,
          ),
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$CreateTeacherToJson(CreateTeacher instance) =>
    <String, dynamic>{
      'aliases': ?instance.aliases,
      'avatar_url': ?instance.avatarUrl,
      'bio': ?instance.bio,
      'campus_id': ?instance.campusId,
      'department_id': ?instance.departmentId,
      'homepage_url': ?instance.homepageUrl,
      'name': instance.name,
      'reason': ?instance.reason,
      'status': ?CreateTeacher._write_status(instance.status),
      'title': ?instance.title,
    };
