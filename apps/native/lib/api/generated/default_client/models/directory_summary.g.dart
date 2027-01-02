// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'directory_summary.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DirectorySummary _$DirectorySummaryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['courses', 'sports', 'teachers', 'variants'],
    requiredKeys: const ['courses', 'sports', 'teachers', 'variants'],
    disallowNullValues: const ['courses', 'sports', 'teachers', 'variants'],
  );
  return DirectorySummary(
    courses: DirectorySummary._read_courses(json['courses']),
    sports: DirectorySummary._read_sports(json['sports']),
    teachers: DirectorySummary._read_teachers(json['teachers']),
    variants: DirectorySummary._read_variants(json['variants']),
  );
}

Map<String, dynamic> _$DirectorySummaryToJson(DirectorySummary instance) =>
    <String, dynamic>{
      'courses': ?DirectorySummary._write_courses(instance.courses),
      'sports': ?DirectorySummary._write_sports(instance.sports),
      'teachers': ?DirectorySummary._write_teachers(instance.teachers),
      'variants': ?DirectorySummary._write_variants(instance.variants),
    };
