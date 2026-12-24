// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'join_request_decision_receipt.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

JoinRequestDecisionReceipt _$JoinRequestDecisionReceiptFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'applicant_id',
      'id',
      'review_note',
      'state',
      'updated_at',
    ],
    requiredKeys: const ['applicant_id', 'id', 'state', 'updated_at'],
    disallowNullValues: const [
      'applicant_id',
      'id',
      'review_note',
      'state',
      'updated_at',
    ],
  );
  return JoinRequestDecisionReceipt(
    applicantId: json['applicant_id'] as String,
    id: json['id'] as String,
    reviewNote: json['review_note'] as String?,
    state: JoinRequestDecisionReceipt._read_state(json['state']),
    updatedAt: JoinRequestDecisionReceipt._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$JoinRequestDecisionReceiptToJson(
  JoinRequestDecisionReceipt instance,
) => <String, dynamic>{
  'applicant_id': instance.applicantId,
  'id': instance.id,
  'review_note': ?instance.reviewNote,
  'state': ?JoinRequestDecisionReceipt._write_state(instance.state),
  'updated_at': ?JoinRequestDecisionReceipt._write_updatedAt(
    instance.updatedAt,
  ),
};
