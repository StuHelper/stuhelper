// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'merge_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MergeInputBody _$MergeInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'reason',
      'source_revision',
      'target_id',
      'target_revision',
    ],
    requiredKeys: const ['source_revision', 'target_id', 'target_revision'],
    disallowNullValues: const [
      'reason',
      'source_revision',
      'target_id',
      'target_revision',
    ],
  );
  return MergeInputBody(
    reason: json['reason'] as String?,
    sourceRevision: MergeInputBody._read_sourceRevision(
      json['source_revision'],
    ),
    targetId: json['target_id'] as String,
    targetRevision: MergeInputBody._read_targetRevision(
      json['target_revision'],
    ),
  );
}

Map<String, dynamic> _$MergeInputBodyToJson(MergeInputBody instance) =>
    <String, dynamic>{
      'reason': ?instance.reason,
      'source_revision': ?MergeInputBody._write_sourceRevision(
        instance.sourceRevision,
      ),
      'target_id': instance.targetId,
      'target_revision': ?MergeInputBody._write_targetRevision(
        instance.targetRevision,
      ),
    };
