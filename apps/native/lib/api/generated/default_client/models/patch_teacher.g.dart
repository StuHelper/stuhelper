// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'patch_teacher.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PatchTeacher _$PatchTeacherFromJson(Map<String, dynamic> json) {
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
      'revision',
      'status',
      'title',
    ],
    requiredKeys: const ['revision'],
    disallowNullValues: const [
      'aliases',
      'avatar_url',
      'bio',
      'homepage_url',
      'name',
      'reason',
      'revision',
      'status',
      'title',
    ],
  );
  return PatchTeacher(
    aliases: (json['aliases'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    avatarUrl: json['avatar_url'] as String?,
    bio: json['bio'] as String?,
    campusId: json['campus_id'] as String?,
    departmentId: json['department_id'] as String?,
    homepageUrl: json['homepage_url'] as String?,
    name: json['name'] as String?,
    reason: json['reason'] as String?,
    revision: PatchTeacher._read_revision(json['revision']),
    status: PatchTeacher._read_status(json['status']),
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$PatchTeacherToJson(PatchTeacher instance) =>
    <String, dynamic>{
      'aliases': ?instance.aliases,
      'avatar_url': ?instance.avatarUrl,
      'bio': ?instance.bio,
      'campus_id': ?instance.campusId,
      'department_id': ?instance.departmentId,
      'homepage_url': ?instance.homepageUrl,
      'name': ?instance.name,
      'reason': ?instance.reason,
      'revision': ?PatchTeacher._write_revision(instance.revision),
      'status': ?PatchTeacher._write_status(instance.status),
      'title': ?instance.title,
    };
