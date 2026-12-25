// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'put_timetable_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PutTimetableBody _$PutTimetableBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'expected_revision',
      'periods',
      'reason',
      'timezone',
      'week_one_start',
    ],
    requiredKeys: const [
      'expected_revision',
      'periods',
      'timezone',
      'week_one_start',
    ],
    disallowNullValues: const [
      'expected_revision',
      'periods',
      'reason',
      'timezone',
      'week_one_start',
    ],
  );
  return PutTimetableBody(
    expectedRevision: PutTimetableBody._read_expectedRevision(
      json['expected_revision'],
    ),
    periods: (json['periods'] as List<dynamic>)
        .map((e) => TimetablePeriod.fromJson(e as Map<String, dynamic>))
        .toList(),
    reason: json['reason'] as String?,
    timezone: json['timezone'] as String,
    weekOneStart: json['week_one_start'] as String,
  );
}

Map<String, dynamic> _$PutTimetableBodyToJson(PutTimetableBody instance) =>
    <String, dynamic>{
      'expected_revision': ?PutTimetableBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'periods': instance.periods.map((e) => e.toJson()).toList(),
      'reason': ?instance.reason,
      'timezone': instance.timezone,
      'week_one_start': instance.weekOneStart,
    };
