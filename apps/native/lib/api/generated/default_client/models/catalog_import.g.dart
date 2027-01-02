// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'catalog_import.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CatalogImport _$CatalogImportFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'classes',
      'courses',
      'coverage',
      'edition',
      'enrollments',
      'error_code',
      'rosters',
      'run_id',
      'source_group',
      'source_times',
      'started_at',
      'status',
      'teachers',
    ],
    requiredKeys: const [
      'classes',
      'courses',
      'coverage',
      'edition',
      'enrollments',
      'error_code',
      'rosters',
      'run_id',
      'source_group',
      'source_times',
      'started_at',
      'status',
      'teachers',
    ],
    disallowNullValues: const [
      'classes',
      'courses',
      'coverage',
      'edition',
      'enrollments',
      'error_code',
      'rosters',
      'run_id',
      'source_group',
      'source_times',
      'started_at',
      'status',
      'teachers',
    ],
  );
  return CatalogImport(
    classes: CatalogImport._read_classes(json['classes']),
    courses: CatalogImport._read_courses(json['courses']),
    coverage: CatalogImport._read_coverage(json['coverage']),
    edition: json['edition'] as String,
    enrollments: CatalogImport._read_enrollments(json['enrollments']),
    errorCode: json['error_code'] as String,
    rosters: CatalogImport._read_rosters(json['rosters']),
    runId: json['run_id'] as String,
    sourceGroup: CatalogImport._read_sourceGroup(json['source_group']),
    sourceTimes: CatalogImport._read_sourceTimes(json['source_times']),
    startedAt: CatalogImport._read_startedAt(json['started_at']),
    status: CatalogImport._read_status(json['status']),
    teachers: CatalogImport._read_teachers(json['teachers']),
  );
}

Map<String, dynamic> _$CatalogImportToJson(CatalogImport instance) =>
    <String, dynamic>{
      'classes': ?CatalogImport._write_classes(instance.classes),
      'courses': ?CatalogImport._write_courses(instance.courses),
      'coverage': ?CatalogImport._write_coverage(instance.coverage),
      'edition': instance.edition,
      'enrollments': ?CatalogImport._write_enrollments(instance.enrollments),
      'error_code': instance.errorCode,
      'rosters': ?CatalogImport._write_rosters(instance.rosters),
      'run_id': instance.runId,
      'source_group': ?CatalogImport._write_sourceGroup(instance.sourceGroup),
      'source_times': ?CatalogImport._write_sourceTimes(instance.sourceTimes),
      'started_at': ?CatalogImport._write_startedAt(instance.startedAt),
      'status': ?CatalogImport._write_status(instance.status),
      'teachers': ?CatalogImport._write_teachers(instance.teachers),
    };
