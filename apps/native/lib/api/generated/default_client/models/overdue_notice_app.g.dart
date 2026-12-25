// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'overdue_notice_app.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OverdueNoticeApp _$OverdueNoticeAppFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'app_id',
      'client_id',
      'name',
      'oldest_created_at',
      'pending_count',
      'state',
    ],
    requiredKeys: const [
      'app_id',
      'client_id',
      'name',
      'oldest_created_at',
      'pending_count',
      'state',
    ],
    disallowNullValues: const [
      'app_id',
      'client_id',
      'name',
      'oldest_created_at',
      'pending_count',
      'state',
    ],
  );
  return OverdueNoticeApp(
    appId: json['app_id'] as String,
    clientId: json['client_id'] as String,
    name: json['name'] as String,
    oldestCreatedAt: OverdueNoticeApp._read_oldestCreatedAt(
      json['oldest_created_at'],
    ),
    pendingCount: OverdueNoticeApp._read_pendingCount(json['pending_count']),
    state: json['state'] as String,
  );
}

Map<String, dynamic> _$OverdueNoticeAppToJson(
  OverdueNoticeApp instance,
) => <String, dynamic>{
  'app_id': instance.appId,
  'client_id': instance.clientId,
  'name': instance.name,
  'oldest_created_at': ?OverdueNoticeApp._write_oldestCreatedAt(
    instance.oldestCreatedAt,
  ),
  'pending_count': ?OverdueNoticeApp._write_pendingCount(instance.pendingCount),
  'state': instance.state,
};
