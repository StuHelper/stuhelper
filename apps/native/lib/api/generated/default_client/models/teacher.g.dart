// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Teacher _$TeacherFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'aliases',
      'avatar_url',
      'bio',
      'campus_id',
      'canonical_id',
      'created_at',
      'department_id',
      'homepage_url',
      'id',
      'name',
      'revision',
      'short_code',
      'status',
      'title',
      'updated_at',
    ],
    requiredKeys: const [
      'aliases',
      'avatar_url',
      'bio',
      'campus_id',
      'canonical_id',
      'created_at',
      'department_id',
      'homepage_url',
      'id',
      'name',
      'revision',
      'short_code',
      'status',
      'title',
      'updated_at',
    ],
    disallowNullValues: const [
      'aliases',
      'avatar_url',
      'bio',
      'created_at',
      'homepage_url',
      'id',
      'name',
      'revision',
      'short_code',
      'status',
      'title',
      'updated_at',
    ],
  );
  return Teacher(
    aliases: (json['aliases'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    avatarUrl: json['avatar_url'] as String,
    bio: json['bio'] as String,
    campusId: json['campus_id'] as String?,
    canonicalId: json['canonical_id'] as String?,
    createdAt: Teacher._read_createdAt(json['created_at']),
    departmentId: json['department_id'] as String?,
    homepageUrl: json['homepage_url'] as String,
    id: json['id'] as String,
    name: json['name'] as String,
    revision: Teacher._read_revision(json['revision']),
    shortCode: json['short_code'] as String,
    status: json['status'] as String,
    title: json['title'] as String,
    updatedAt: Teacher._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$TeacherToJson(Teacher instance) => <String, dynamic>{
  'aliases': instance.aliases,
  'avatar_url': instance.avatarUrl,
  'bio': instance.bio,
  'campus_id': instance.campusId,
  'canonical_id': instance.canonicalId,
  'created_at': ?Teacher._write_createdAt(instance.createdAt),
  'department_id': instance.departmentId,
  'homepage_url': instance.homepageUrl,
  'id': instance.id,
  'name': instance.name,
  'revision': ?Teacher._write_revision(instance.revision),
  'short_code': instance.shortCode,
  'status': instance.status,
  'title': instance.title,
  'updated_at': ?Teacher._write_updatedAt(instance.updatedAt),
};
