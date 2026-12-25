// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'timetable.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Timetable _$TimetableFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'periods',
      'revision',
      'school_id',
      'term_id',
      'timezone',
      'updated_at',
      'week_one_start',
    ],
    requiredKeys: const [
      'periods',
      'revision',
      'school_id',
      'term_id',
      'timezone',
      'week_one_start',
    ],
    disallowNullValues: const [
      'periods',
      'revision',
      'school_id',
      'term_id',
      'timezone',
      'updated_at',
      'week_one_start',
    ],
  );
  return Timetable(
    periods: (json['periods'] as List<dynamic>)
        .map((e) => TimetablePeriod.fromJson(e as Map<String, dynamic>))
        .toList(),
    revision: Timetable._read_revision(json['revision']),
    schoolId: json['school_id'] as String,
    termId: json['term_id'] as String,
    timezone: json['timezone'] as String,
    updatedAt: Timetable._read_updatedAt(json['updated_at']),
    weekOneStart: json['week_one_start'] as String,
  );
}

Map<String, dynamic> _$TimetableToJson(Timetable instance) => <String, dynamic>{
  'periods': instance.periods.map((e) => e.toJson()).toList(),
  'revision': ?Timetable._write_revision(instance.revision),
  'school_id': instance.schoolId,
  'term_id': instance.termId,
  'timezone': instance.timezone,
  'updated_at': ?Timetable._write_updatedAt(instance.updatedAt),
  'week_one_start': instance.weekOneStart,
};
