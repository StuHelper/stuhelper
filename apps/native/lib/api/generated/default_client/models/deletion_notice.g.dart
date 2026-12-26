// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'deletion_notice.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeletionNotice _$DeletionNoticeFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'ack_note',
      'acknowledged_at',
      'acknowledgement',
      'app_id',
      'created_at',
      'id',
      'reason',
      'scopes',
      'user_ref',
    ],
    requiredKeys: const [
      'ack_note',
      'acknowledgement',
      'app_id',
      'created_at',
      'id',
      'reason',
      'scopes',
      'user_ref',
    ],
    disallowNullValues: const [
      'ack_note',
      'acknowledged_at',
      'acknowledgement',
      'app_id',
      'created_at',
      'id',
      'reason',
      'scopes',
      'user_ref',
    ],
  );
  return DeletionNotice(
    ackNote: json['ack_note'] as String,
    acknowledgedAt: DeletionNotice._read_acknowledgedAt(
      json['acknowledged_at'],
    ),
    acknowledgement: DeletionNotice._read_acknowledgement(
      json['acknowledgement'],
    ),
    appId: json['app_id'] as String,
    createdAt: DeletionNotice._read_createdAt(json['created_at']),
    id: json['id'] as String,
    reason: json['reason'] as String,
    scopes: (json['scopes'] as List<dynamic>).map((e) => e as String).toList(),
    userRef: json['user_ref'] as String,
  );
}

Map<String, dynamic> _$DeletionNoticeToJson(DeletionNotice instance) =>
    <String, dynamic>{
      'ack_note': instance.ackNote,
      'acknowledged_at': ?DeletionNotice._write_acknowledgedAt(
        instance.acknowledgedAt,
      ),
      'acknowledgement': ?DeletionNotice._write_acknowledgement(
        instance.acknowledgement,
      ),
      'app_id': instance.appId,
      'created_at': ?DeletionNotice._write_createdAt(instance.createdAt),
      'id': instance.id,
      'reason': instance.reason,
      'scopes': instance.scopes,
      'user_ref': instance.userRef,
    };
