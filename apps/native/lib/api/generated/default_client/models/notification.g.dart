// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'notification.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Notification _$NotificationFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'actor_count',
      'box',
      'created_at',
      'id',
      'kind',
      'params',
      'read_at',
      'reason_code',
      'source_module',
      'target_code',
      'target_id',
      'target_kind',
      'target_status',
      'target_title',
      'title_key',
      'updated_at',
    ],
    requiredKeys: const [
      'actor_count',
      'box',
      'created_at',
      'id',
      'kind',
      'params',
      'read_at',
      'reason_code',
      'source_module',
      'target_code',
      'target_id',
      'target_kind',
      'target_status',
      'target_title',
      'title_key',
      'updated_at',
    ],
    disallowNullValues: const [
      'actor_count',
      'box',
      'created_at',
      'id',
      'kind',
      'params',
      'reason_code',
      'source_module',
      'target_code',
      'target_kind',
      'target_status',
      'target_title',
      'title_key',
      'updated_at',
    ],
  );
  return Notification(
    actorCount: Notification._read_actorCount(json['actor_count']),
    box: json['box'] as String,
    createdAt: Notification._read_createdAt(json['created_at']),
    id: json['id'] as String,
    kind: json['kind'] as String,
    params: NotificationParams.fromJson(json['params'] as Map<String, dynamic>),
    readAt: Notification._read_readAt(json['read_at']),
    reasonCode: json['reason_code'] as String,
    sourceModule: json['source_module'] as String,
    targetCode: json['target_code'] as String,
    targetId: json['target_id'] as String?,
    targetKind: json['target_kind'] as String,
    targetStatus: json['target_status'] as String,
    targetTitle: json['target_title'] as String,
    titleKey: json['title_key'] as String,
    updatedAt: Notification._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$NotificationToJson(Notification instance) =>
    <String, dynamic>{
      'actor_count': ?Notification._write_actorCount(instance.actorCount),
      'box': instance.box,
      'created_at': ?Notification._write_createdAt(instance.createdAt),
      'id': instance.id,
      'kind': instance.kind,
      'params': instance.params.toJson(),
      'read_at': Notification._write_readAt(instance.readAt),
      'reason_code': instance.reasonCode,
      'source_module': instance.sourceModule,
      'target_code': instance.targetCode,
      'target_id': instance.targetId,
      'target_kind': instance.targetKind,
      'target_status': instance.targetStatus,
      'target_title': instance.targetTitle,
      'title_key': instance.titleKey,
      'updated_at': ?Notification._write_updatedAt(instance.updatedAt),
    };
