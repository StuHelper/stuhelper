// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'closure_event.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ClosureEvent _$ClosureEventFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['action', 'at', 'id', 'user_id'],
    requiredKeys: const ['action', 'at', 'id', 'user_id'],
    disallowNullValues: const ['action', 'at', 'id', 'user_id'],
  );
  return ClosureEvent(
    action: json['action'] as String,
    at: ClosureEvent._read_at(json['at']),
    id: json['id'] as String,
    userId: json['user_id'] as String,
  );
}

Map<String, dynamic> _$ClosureEventToJson(ClosureEvent instance) =>
    <String, dynamic>{
      'action': instance.action,
      'at': ?ClosureEvent._write_at(instance.at),
      'id': instance.id,
      'user_id': instance.userId,
    };
