// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'retention_summary.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RetentionSummary _$RetentionSummaryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'aggregation_seconds',
      'fallbacks',
      'quota_bytes',
      'read_days',
      'unread_days',
      'used_bytes',
    ],
    requiredKeys: const [
      'aggregation_seconds',
      'fallbacks',
      'quota_bytes',
      'read_days',
      'unread_days',
      'used_bytes',
    ],
    disallowNullValues: const [
      'aggregation_seconds',
      'fallbacks',
      'quota_bytes',
      'read_days',
      'unread_days',
      'used_bytes',
    ],
  );
  return RetentionSummary(
    aggregationSeconds: RetentionSummary._read_aggregationSeconds(
      json['aggregation_seconds'],
    ),
    fallbacks: RetentionSummary._read_fallbacks(json['fallbacks']),
    quotaBytes: RetentionSummary._read_quotaBytes(json['quota_bytes']),
    readDays: RetentionSummary._read_readDays(json['read_days']),
    unreadDays: RetentionSummary._read_unreadDays(json['unread_days']),
    usedBytes: RetentionSummary._read_usedBytes(json['used_bytes']),
  );
}

Map<String, dynamic> _$RetentionSummaryToJson(RetentionSummary instance) =>
    <String, dynamic>{
      'aggregation_seconds': ?RetentionSummary._write_aggregationSeconds(
        instance.aggregationSeconds,
      ),
      'fallbacks': ?RetentionSummary._write_fallbacks(instance.fallbacks),
      'quota_bytes': ?RetentionSummary._write_quotaBytes(instance.quotaBytes),
      'read_days': ?RetentionSummary._write_readDays(instance.readDays),
      'unread_days': ?RetentionSummary._write_unreadDays(instance.unreadDays),
      'used_bytes': ?RetentionSummary._write_usedBytes(instance.usedBytes),
    };
