// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_decision.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewDecision _$ReviewDecisionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'action',
      'category',
      'content_kind',
      'created_at',
      'id',
      'reason',
      'target_revision',
      'ticket_no',
    ],
    requiredKeys: const [
      'action',
      'category',
      'content_kind',
      'created_at',
      'id',
      'reason',
      'target_revision',
      'ticket_no',
    ],
    disallowNullValues: const [
      'action',
      'category',
      'content_kind',
      'created_at',
      'id',
      'reason',
      'target_revision',
      'ticket_no',
    ],
  );
  return ReviewDecision(
    action: json['action'] as String,
    category: json['category'] as String,
    contentKind: json['content_kind'] as String,
    createdAt: ReviewDecision._read_createdAt(json['created_at']),
    id: json['id'] as String,
    reason: json['reason'] as String,
    targetRevision: ReviewDecision._read_targetRevision(
      json['target_revision'],
    ),
    ticketNo: json['ticket_no'] as String,
  );
}

Map<String, dynamic> _$ReviewDecisionToJson(ReviewDecision instance) =>
    <String, dynamic>{
      'action': instance.action,
      'category': instance.category,
      'content_kind': instance.contentKind,
      'created_at': ?ReviewDecision._write_createdAt(instance.createdAt),
      'id': instance.id,
      'reason': instance.reason,
      'target_revision': ?ReviewDecision._write_targetRevision(
        instance.targetRevision,
      ),
      'ticket_no': instance.ticketNo,
    };
