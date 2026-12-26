// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'rollback_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RollbackInputBody _$RollbackInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'expected_page_revision',
      'reason',
      'summary',
      'target_revision_id',
    ],
    requiredKeys: const [
      'expected_page_revision',
      'summary',
      'target_revision_id',
    ],
    disallowNullValues: const [
      'expected_page_revision',
      'reason',
      'summary',
      'target_revision_id',
    ],
  );
  return RollbackInputBody(
    expectedPageRevision: RollbackInputBody._read_expectedPageRevision(
      json['expected_page_revision'],
    ),
    reason: json['reason'] as String?,
    summary: json['summary'] as String,
    targetRevisionId: json['target_revision_id'] as String,
  );
}

Map<String, dynamic> _$RollbackInputBodyToJson(RollbackInputBody instance) =>
    <String, dynamic>{
      'expected_page_revision': ?RollbackInputBody._write_expectedPageRevision(
        instance.expectedPageRevision,
      ),
      'reason': ?instance.reason,
      'summary': instance.summary,
      'target_revision_id': instance.targetRevisionId,
    };
