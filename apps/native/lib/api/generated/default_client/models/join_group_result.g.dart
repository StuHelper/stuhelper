// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'join_group_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

JoinGroupResult _$JoinGroupResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['group_id', 'request_id', 'short_code', 'status'],
    requiredKeys: const ['group_id', 'short_code', 'status'],
    disallowNullValues: const [
      'group_id',
      'request_id',
      'short_code',
      'status',
    ],
  );
  return JoinGroupResult(
    groupId: json['group_id'] as String,
    requestId: json['request_id'] as String?,
    shortCode: json['short_code'] as String,
    status: JoinGroupResult._read_status(json['status']),
  );
}

Map<String, dynamic> _$JoinGroupResultToJson(JoinGroupResult instance) =>
    <String, dynamic>{
      'group_id': instance.groupId,
      'request_id': ?instance.requestId,
      'short_code': instance.shortCode,
      'status': ?JoinGroupResult._write_status(instance.status),
    };
