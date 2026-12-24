// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'moderation_summary.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ModerationSummary _$ModerationSummaryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'by_category',
      'decided',
      'failed',
      'kinds',
      'modules',
      'waiting',
    ],
    requiredKeys: const [
      'by_category',
      'decided',
      'failed',
      'kinds',
      'modules',
      'waiting',
    ],
    disallowNullValues: const [
      'by_category',
      'decided',
      'failed',
      'kinds',
      'modules',
      'waiting',
    ],
  );
  return ModerationSummary(
    byCategory: ModerationSummary._read_byCategory(json['by_category']),
    decided: ModerationSummary._read_decided(json['decided']),
    failed: ModerationSummary._read_failed(json['failed']),
    kinds: (json['kinds'] as List<dynamic>)
        .map((e) => KindSpec.fromJson(e as Map<String, dynamic>))
        .toList(),
    modules: (json['modules'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    waiting: ModerationSummary._read_waiting(json['waiting']),
  );
}

Map<String, dynamic> _$ModerationSummaryToJson(ModerationSummary instance) =>
    <String, dynamic>{
      'by_category': ?ModerationSummary._write_byCategory(instance.byCategory),
      'decided': ?ModerationSummary._write_decided(instance.decided),
      'failed': ?ModerationSummary._write_failed(instance.failed),
      'kinds': instance.kinds.map((e) => e.toJson()).toList(),
      'modules': instance.modules,
      'waiting': ?ModerationSummary._write_waiting(instance.waiting),
    };
