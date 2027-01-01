// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'structure.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Structure _$StructureFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campuses',
      'categories',
      'code',
      'created_at',
      'departments',
      'description',
      'english_name',
      'id',
      'my_schedule_enabled',
      'name',
      'natures',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
    requiredKeys: const [
      'campuses',
      'categories',
      'code',
      'created_at',
      'departments',
      'description',
      'english_name',
      'id',
      'my_schedule_enabled',
      'name',
      'natures',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
    disallowNullValues: const [
      'campuses',
      'categories',
      'code',
      'created_at',
      'departments',
      'description',
      'english_name',
      'id',
      'my_schedule_enabled',
      'name',
      'natures',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
  );
  return Structure(
    campuses: (json['campuses'] as List<dynamic>)
        .map((e) => Campus.fromJson(e as Map<String, dynamic>))
        .toList(),
    categories: (json['categories'] as List<dynamic>)
        .map((e) => Taxonomy.fromJson(e as Map<String, dynamic>))
        .toList(),
    code: json['code'] as String,
    createdAt: Structure._read_createdAt(json['created_at']),
    departments: (json['departments'] as List<dynamic>)
        .map((e) => Department.fromJson(e as Map<String, dynamic>))
        .toList(),
    description: json['description'] as String,
    englishName: json['english_name'] as String,
    id: json['id'] as String,
    myScheduleEnabled: json['my_schedule_enabled'] as bool,
    name: json['name'] as String,
    natures: (json['natures'] as List<dynamic>)
        .map((e) => Taxonomy.fromJson(e as Map<String, dynamic>))
        .toList(),
    revision: Structure._read_revision(json['revision']),
    shortName: json['short_name'] as String,
    slug: json['slug'] as String,
    status: json['status'] as String,
    updatedAt: Structure._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$StructureToJson(Structure instance) => <String, dynamic>{
  'campuses': instance.campuses.map((e) => e.toJson()).toList(),
  'categories': instance.categories.map((e) => e.toJson()).toList(),
  'code': instance.code,
  'created_at': ?Structure._write_createdAt(instance.createdAt),
  'departments': instance.departments.map((e) => e.toJson()).toList(),
  'description': instance.description,
  'english_name': instance.englishName,
  'id': instance.id,
  'my_schedule_enabled': instance.myScheduleEnabled,
  'name': instance.name,
  'natures': instance.natures.map((e) => e.toJson()).toList(),
  'revision': ?Structure._write_revision(instance.revision),
  'short_name': instance.shortName,
  'slug': instance.slug,
  'status': instance.status,
  'updated_at': ?Structure._write_updatedAt(instance.updatedAt),
};
