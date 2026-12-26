// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'report_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReportInputBody _$ReportInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['category', 'reason', 'revision_id'],
    requiredKeys: const ['category', 'reason', 'revision_id'],
    disallowNullValues: const ['category', 'reason', 'revision_id'],
  );
  return ReportInputBody(
    category: json['category'] as String,
    reason: json['reason'] as String,
    revisionId: json['revision_id'] as String,
  );
}

Map<String, dynamic> _$ReportInputBodyToJson(ReportInputBody instance) =>
    <String, dynamic>{
      'category': instance.category,
      'reason': instance.reason,
      'revision_id': instance.revisionId,
    };
