// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'receipt.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Receipt _$ReceiptFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'revision', 'short_code', 'state', 'task_id'],
    requiredKeys: const ['id', 'revision', 'short_code', 'state'],
    disallowNullValues: const [
      'id',
      'revision',
      'short_code',
      'state',
      'task_id',
    ],
  );
  return Receipt(
    id: json['id'] as String,
    revision: Receipt._read_revision(json['revision']),
    shortCode: json['short_code'] as String,
    state: json['state'] as String,
    taskId: json['task_id'] as String?,
  );
}

Map<String, dynamic> _$ReceiptToJson(Receipt instance) => <String, dynamic>{
  'id': instance.id,
  'revision': ?Receipt._write_revision(instance.revision),
  'short_code': instance.shortCode,
  'state': instance.state,
  'task_id': ?instance.taskId,
};
