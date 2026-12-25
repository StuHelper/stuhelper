// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'schedule_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ScheduleResponse _$ScheduleResponseFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'timetable'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'timetable'],
  );
  return ScheduleResponse(
    items: (json['items'] as List<dynamic>)
        .map((e) => ScheduleItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    timetable: json['timetable'] == null
        ? null
        : Timetable.fromJson(json['timetable'] as Map<String, dynamic>),
  );
}

Map<String, dynamic> _$ScheduleResponseToJson(ScheduleResponse instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'timetable': ?instance.timetable?.toJson(),
    };
