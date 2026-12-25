// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'class_schedule.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ClassSchedule _$ClassScheduleFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'end_period',
      'id',
      'location',
      'revision',
      'start_period',
      'time_text',
      'weekday',
      'weeks',
    ],
    requiredKeys: const ['id', 'location', 'revision', 'time_text', 'weeks'],
    disallowNullValues: const [
      'end_period',
      'id',
      'location',
      'revision',
      'start_period',
      'time_text',
      'weekday',
      'weeks',
    ],
  );
  return ClassSchedule(
    endPeriod: ClassSchedule._read_endPeriod(json['end_period']),
    id: json['id'] as String,
    location: json['location'] as String,
    revision: ClassSchedule._read_revision(json['revision']),
    startPeriod: ClassSchedule._read_startPeriod(json['start_period']),
    timeText: json['time_text'] as String,
    weekday: ClassSchedule._read_weekday(json['weekday']),
    weeks: ClassSchedule._read_weeks(json['weeks']),
  );
}

Map<String, dynamic> _$ClassScheduleToJson(ClassSchedule instance) =>
    <String, dynamic>{
      'end_period': ?ClassSchedule._write_endPeriod(instance.endPeriod),
      'id': instance.id,
      'location': instance.location,
      'revision': ?ClassSchedule._write_revision(instance.revision),
      'start_period': ?ClassSchedule._write_startPeriod(instance.startPeriod),
      'time_text': instance.timeText,
      'weekday': ?ClassSchedule._write_weekday(instance.weekday),
      'weeks': ?ClassSchedule._write_weeks(instance.weeks),
    };
