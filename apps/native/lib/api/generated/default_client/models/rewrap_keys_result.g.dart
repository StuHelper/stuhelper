// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'rewrap_keys_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RewrapKeysResult _$RewrapKeysResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'active_key_id',
      'done',
      'next_after',
      'remaining',
      'rewrapped',
    ],
    requiredKeys: const ['active_key_id', 'done', 'remaining', 'rewrapped'],
    disallowNullValues: const [
      'active_key_id',
      'done',
      'next_after',
      'remaining',
      'rewrapped',
    ],
  );
  return RewrapKeysResult(
    activeKeyId: json['active_key_id'] as String,
    done: json['done'] as bool,
    nextAfter: json['next_after'] as String?,
    remaining: RewrapKeysResult._read_remaining(json['remaining']),
    rewrapped: RewrapKeysResult._read_rewrapped(json['rewrapped']),
  );
}

Map<String, dynamic> _$RewrapKeysResultToJson(RewrapKeysResult instance) =>
    <String, dynamic>{
      'active_key_id': instance.activeKeyId,
      'done': instance.done,
      'next_after': ?instance.nextAfter,
      'remaining': ?RewrapKeysResult._write_remaining(instance.remaining),
      'rewrapped': ?RewrapKeysResult._write_rewrapped(instance.rewrapped),
    };
