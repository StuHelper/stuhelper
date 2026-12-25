// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'overview_card.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OverviewCard _$OverviewCardFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['count', 'danger', 'key', 'route_path'],
    requiredKeys: const ['count', 'danger', 'key', 'route_path'],
    disallowNullValues: const ['count', 'danger', 'key', 'route_path'],
  );
  return OverviewCard(
    count: OverviewCard._read_count(json['count']),
    danger: json['danger'] as bool,
    key: json['key'] as String,
    routePath: json['route_path'] as String,
  );
}

Map<String, dynamic> _$OverviewCardToJson(OverviewCard instance) =>
    <String, dynamic>{
      'count': ?OverviewCard._write_count(instance.count),
      'danger': instance.danger,
      'key': instance.key,
      'route_path': instance.routePath,
    };
