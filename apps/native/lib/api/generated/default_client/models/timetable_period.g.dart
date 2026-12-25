// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'timetable_period.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TimetablePeriod _$TimetablePeriodFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['end', 'number', 'start'],
    requiredKeys: const ['end', 'number', 'start'],
    disallowNullValues: const ['end', 'number', 'start'],
  );
  return TimetablePeriod(
    end: json['end'] as String,
    number: TimetablePeriod._read_number(json['number']),
    start: json['start'] as String,
  );
}

Map<String, dynamic> _$TimetablePeriodToJson(TimetablePeriod instance) =>
    <String, dynamic>{
      'end': instance.end,
      'number': ?TimetablePeriod._write_number(instance.number),
      'start': instance.start,
    };
