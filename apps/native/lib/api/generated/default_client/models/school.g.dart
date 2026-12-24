// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'school.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

School _$SchoolFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'code',
      'created_at',
      'description',
      'english_name',
      'id',
      'name',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
    requiredKeys: const [
      'code',
      'created_at',
      'description',
      'english_name',
      'id',
      'name',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
    disallowNullValues: const [
      'code',
      'created_at',
      'description',
      'english_name',
      'id',
      'name',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
  );
  return School(
    code: json['code'] as String,
    createdAt: School._read_createdAt(json['created_at']),
    description: json['description'] as String,
    englishName: json['english_name'] as String,
    id: json['id'] as String,
    name: json['name'] as String,
    revision: School._read_revision(json['revision']),
    shortName: json['short_name'] as String,
    slug: json['slug'] as String,
    status: json['status'] as String,
    updatedAt: School._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$SchoolToJson(School instance) => <String, dynamic>{
  'code': instance.code,
  'created_at': ?School._write_createdAt(instance.createdAt),
  'description': instance.description,
  'english_name': instance.englishName,
  'id': instance.id,
  'name': instance.name,
  'revision': ?School._write_revision(instance.revision),
  'short_name': instance.shortName,
  'slug': instance.slug,
  'status': instance.status,
  'updated_at': ?School._write_updatedAt(instance.updatedAt),
};
