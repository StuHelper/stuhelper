// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'next_class_day.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NextClassDay _$NextClassDayFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'date',
      'items',
      'reason',
      'state',
      'time_zone',
      'today_date',
      'today_items',
      'tomorrow_date',
      'tomorrow_items',
    ],
    requiredKeys: const [
      'date',
      'items',
      'reason',
      'state',
      'time_zone',
      'today_items',
      'tomorrow_items',
    ],
    disallowNullValues: const [
      'items',
      'reason',
      'state',
      'time_zone',
      'today_date',
      'today_items',
      'tomorrow_date',
      'tomorrow_items',
    ],
  );
  return NextClassDay(
    date: json['date'] as String?,
    items: (json['items'] as List<dynamic>)
        .map((e) => NextLesson.fromJson(e as Map<String, dynamic>))
        .toList(),
    reason: json['reason'] as String,
    state: NextClassDay._read_state(json['state']),
    timeZone: json['time_zone'] as String,
    todayDate: json['today_date'] as String?,
    todayItems: (json['today_items'] as List<dynamic>)
        .map((e) => NextLesson.fromJson(e as Map<String, dynamic>))
        .toList(),
    tomorrowDate: json['tomorrow_date'] as String?,
    tomorrowItems: (json['tomorrow_items'] as List<dynamic>)
        .map((e) => NextLesson.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$NextClassDayToJson(NextClassDay instance) =>
    <String, dynamic>{
      'date': instance.date,
      'items': instance.items.map((e) => e.toJson()).toList(),
      'reason': instance.reason,
      'state': ?NextClassDay._write_state(instance.state),
      'time_zone': instance.timeZone,
      'today_date': ?instance.todayDate,
      'today_items': instance.todayItems.map((e) => e.toJson()).toList(),
      'tomorrow_date': ?instance.tomorrowDate,
      'tomorrow_items': instance.tomorrowItems.map((e) => e.toJson()).toList(),
    };
