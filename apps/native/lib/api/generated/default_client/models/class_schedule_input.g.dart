// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'class_schedule_input.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ClassScheduleInput _$ClassScheduleInputFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'end_period',
      'location',
      'start_period',
      'time_text',
      'weekday',
      'weeks',
    ],
    disallowNullValues: const [
      'end_period',
      'location',
      'start_period',
      'time_text',
      'weekday',
    ],
  );
  return ClassScheduleInput(
    endPeriod: ClassScheduleInput._read_endPeriod(json['end_period']),
    location: json['location'] as String?,
    startPeriod: ClassScheduleInput._read_startPeriod(json['start_period']),
    timeText: json['time_text'] as String?,
    weekday: ClassScheduleInput._read_weekday(json['weekday']),
    weeks: ClassScheduleInput._read_weeks(json['weeks']),
  );
}

Map<String, dynamic> _$ClassScheduleInputToJson(
  ClassScheduleInput instance,
) => <String, dynamic>{
  'end_period': ?ClassScheduleInput._write_endPeriod(instance.endPeriod),
  'location': ?instance.location,
  'start_period': ?ClassScheduleInput._write_startPeriod(instance.startPeriod),
  'time_text': ?instance.timeText,
  'weekday': ?ClassScheduleInput._write_weekday(instance.weekday),
  'weeks': ?ClassScheduleInput._write_weeks(instance.weeks),
};
