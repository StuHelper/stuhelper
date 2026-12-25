// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'my_teacher_homepage_request_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MyTeacherHomepageRequestItem _$MyTeacherHomepageRequestItemFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'created_at',
      'decided_at',
      'decision_action',
      'decision_reason',
      'id',
      'payload',
      'photo_asset_id',
      'reason',
      'state',
      'ticket_no',
    ],
    requiredKeys: const [
      'created_at',
      'id',
      'payload',
      'reason',
      'state',
      'ticket_no',
    ],
    disallowNullValues: const [
      'created_at',
      'decided_at',
      'decision_action',
      'decision_reason',
      'id',
      'payload',
      'photo_asset_id',
      'reason',
      'state',
      'ticket_no',
    ],
  );
  return MyTeacherHomepageRequestItem(
    createdAt: MyTeacherHomepageRequestItem._read_createdAt(json['created_at']),
    decidedAt: MyTeacherHomepageRequestItem._read_decidedAt(json['decided_at']),
    decisionAction: json['decision_action'] as String?,
    decisionReason: json['decision_reason'] as String?,
    id: json['id'] as String,
    payload: TeacherHomepageRequestPayload.fromJson(
      json['payload'] as Map<String, dynamic>,
    ),
    photoAssetId: json['photo_asset_id'] as String?,
    reason: json['reason'] as String,
    state: MyTeacherHomepageRequestItem._read_state(json['state']),
    ticketNo: json['ticket_no'] as String,
  );
}

Map<String, dynamic> _$MyTeacherHomepageRequestItemToJson(
  MyTeacherHomepageRequestItem instance,
) => <String, dynamic>{
  'created_at': ?MyTeacherHomepageRequestItem._write_createdAt(
    instance.createdAt,
  ),
  'decided_at': ?MyTeacherHomepageRequestItem._write_decidedAt(
    instance.decidedAt,
  ),
  'decision_action': ?instance.decisionAction,
  'decision_reason': ?instance.decisionReason,
  'id': instance.id,
  'payload': instance.payload.toJson(),
  'photo_asset_id': ?instance.photoAssetId,
  'reason': instance.reason,
  'state': ?MyTeacherHomepageRequestItem._write_state(instance.state),
  'ticket_no': instance.ticketNo,
};
