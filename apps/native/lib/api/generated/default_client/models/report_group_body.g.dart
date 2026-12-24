// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'report_group_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReportGroupBody _$ReportGroupBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['category', 'kind', 'reason'],
    requiredKeys: const ['kind', 'reason'],
    disallowNullValues: const ['category', 'kind', 'reason'],
  );
  return ReportGroupBody(
    category: json['category'] as String?,
    kind: ReportGroupBody._read_kind(json['kind']),
    reason: json['reason'] as String,
  );
}

Map<String, dynamic> _$ReportGroupBodyToJson(ReportGroupBody instance) =>
    <String, dynamic>{
      'category': ?instance.category,
      'kind': ?ReportGroupBody._write_kind(instance.kind),
      'reason': instance.reason,
    };
