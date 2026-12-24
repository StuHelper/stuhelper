// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'decision_receipt.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DecisionReceipt _$DecisionReceiptFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'id',
      'revision',
      'state',
      'target_id',
      'target_revision',
      'target_state',
    ],
    requiredKeys: const [
      'id',
      'revision',
      'state',
      'target_id',
      'target_revision',
      'target_state',
    ],
    disallowNullValues: const [
      'id',
      'revision',
      'state',
      'target_id',
      'target_revision',
      'target_state',
    ],
  );
  return DecisionReceipt(
    id: json['id'] as String,
    revision: DecisionReceipt._read_revision(json['revision']),
    state: json['state'] as String,
    targetId: json['target_id'] as String,
    targetRevision: DecisionReceipt._read_targetRevision(
      json['target_revision'],
    ),
    targetState: json['target_state'] as String,
  );
}

Map<String, dynamic> _$DecisionReceiptToJson(DecisionReceipt instance) =>
    <String, dynamic>{
      'id': instance.id,
      'revision': ?DecisionReceipt._write_revision(instance.revision),
      'state': instance.state,
      'target_id': instance.targetId,
      'target_revision': ?DecisionReceipt._write_targetRevision(
        instance.targetRevision,
      ),
      'target_state': instance.targetState,
    };
