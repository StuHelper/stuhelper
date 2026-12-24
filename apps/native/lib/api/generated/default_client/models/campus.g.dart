// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'campus.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Campus _$CampusFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'created_at',
      'id',
      'name',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
    requiredKeys: const [
      'created_at',
      'id',
      'name',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
    disallowNullValues: const [
      'created_at',
      'id',
      'name',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
  );
  return Campus(
    createdAt: Campus._read_createdAt(json['created_at']),
    id: json['id'] as String,
    name: json['name'] as String,
    revision: Campus._read_revision(json['revision']),
    shortName: json['short_name'] as String,
    slug: json['slug'] as String,
    status: json['status'] as String,
    updatedAt: Campus._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$CampusToJson(Campus instance) => <String, dynamic>{
  'created_at': ?Campus._write_createdAt(instance.createdAt),
  'id': instance.id,
  'name': instance.name,
  'revision': ?Campus._write_revision(instance.revision),
  'short_name': instance.shortName,
  'slug': instance.slug,
  'status': instance.status,
  'updated_at': ?Campus._write_updatedAt(instance.updatedAt),
};
