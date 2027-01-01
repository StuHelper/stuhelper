// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'school_summary.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SchoolSummary _$SchoolSummaryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campuses',
      'code',
      'created_at',
      'description',
      'english_name',
      'id',
      'my_schedule_enabled',
      'name',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
    requiredKeys: const [
      'campuses',
      'code',
      'created_at',
      'description',
      'english_name',
      'id',
      'my_schedule_enabled',
      'name',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
    disallowNullValues: const [
      'campuses',
      'code',
      'created_at',
      'description',
      'english_name',
      'id',
      'my_schedule_enabled',
      'name',
      'revision',
      'short_name',
      'slug',
      'status',
      'updated_at',
    ],
  );
  return SchoolSummary(
    campuses: (json['campuses'] as List<dynamic>)
        .map((e) => Campus.fromJson(e as Map<String, dynamic>))
        .toList(),
    code: json['code'] as String,
    createdAt: SchoolSummary._read_createdAt(json['created_at']),
    description: json['description'] as String,
    englishName: json['english_name'] as String,
    id: json['id'] as String,
    myScheduleEnabled: json['my_schedule_enabled'] as bool,
    name: json['name'] as String,
    revision: SchoolSummary._read_revision(json['revision']),
    shortName: json['short_name'] as String,
    slug: json['slug'] as String,
    status: json['status'] as String,
    updatedAt: SchoolSummary._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$SchoolSummaryToJson(SchoolSummary instance) =>
    <String, dynamic>{
      'campuses': instance.campuses.map((e) => e.toJson()).toList(),
      'code': instance.code,
      'created_at': ?SchoolSummary._write_createdAt(instance.createdAt),
      'description': instance.description,
      'english_name': instance.englishName,
      'id': instance.id,
      'my_schedule_enabled': instance.myScheduleEnabled,
      'name': instance.name,
      'revision': ?SchoolSummary._write_revision(instance.revision),
      'short_name': instance.shortName,
      'slug': instance.slug,
      'status': instance.status,
      'updated_at': ?SchoolSummary._write_updatedAt(instance.updatedAt),
    };
