// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'unread_summary.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UnreadSummary _$UnreadSummaryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['by_box', 'count', 'latest_updated_at'],
    requiredKeys: const ['by_box', 'count'],
    disallowNullValues: const ['by_box', 'count', 'latest_updated_at'],
  );
  return UnreadSummary(
    byBox: UnreadByBox.fromJson(json['by_box'] as Map<String, dynamic>),
    count: UnreadSummary._read_count(json['count']),
    latestUpdatedAt: UnreadSummary._read_latestUpdatedAt(
      json['latest_updated_at'],
    ),
  );
}

Map<String, dynamic> _$UnreadSummaryToJson(UnreadSummary instance) =>
    <String, dynamic>{
      'by_box': instance.byBox.toJson(),
      'count': ?UnreadSummary._write_count(instance.count),
      'latest_updated_at': ?UnreadSummary._write_latestUpdatedAt(
        instance.latestUpdatedAt,
      ),
    };
