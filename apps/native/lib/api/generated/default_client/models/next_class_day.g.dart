// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'next_class_day.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NextClassDay _$NextClassDayFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['date', 'items', 'reason', 'state', 'time_zone'],
    requiredKeys: const ['date', 'items', 'reason', 'state', 'time_zone'],
    disallowNullValues: const ['items', 'reason', 'state', 'time_zone'],
  );
  return NextClassDay(
    date: json['date'] as String?,
    items: (json['items'] as List<dynamic>)
        .map((e) => NextLesson.fromJson(e as Map<String, dynamic>))
        .toList(),
    reason: json['reason'] as String,
    state: NextClassDay._read_state(json['state']),
    timeZone: json['time_zone'] as String,
  );
}

Map<String, dynamic> _$NextClassDayToJson(NextClassDay instance) =>
    <String, dynamic>{
      'date': instance.date,
      'items': instance.items.map((e) => e.toJson()).toList(),
      'reason': instance.reason,
      'state': ?NextClassDay._write_state(instance.state),
      'time_zone': instance.timeZone,
    };
