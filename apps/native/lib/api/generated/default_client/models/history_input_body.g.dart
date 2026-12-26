// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'history_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

HistoryInputBody _$HistoryInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['reason', 'revision_id'],
    requiredKeys: const ['revision_id'],
    disallowNullValues: const ['reason', 'revision_id'],
  );
  return HistoryInputBody(
    reason: json['reason'] as String?,
    revisionId: json['revision_id'] as String,
  );
}

Map<String, dynamic> _$HistoryInputBodyToJson(HistoryInputBody instance) =>
    <String, dynamic>{
      'reason': ?instance.reason,
      'revision_id': instance.revisionId,
    };
