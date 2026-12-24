// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'action_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ActionResult _$ActionResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['append_id', 'state', 'task_id'],
    requiredKeys: const ['state'],
    disallowNullValues: const ['append_id', 'state', 'task_id'],
  );
  return ActionResult(
    appendId: json['append_id'] as String?,
    state: json['state'] as String,
    taskId: json['task_id'] as String?,
  );
}

Map<String, dynamic> _$ActionResultToJson(ActionResult instance) =>
    <String, dynamic>{
      'append_id': ?instance.appendId,
      'state': instance.state,
      'task_id': ?instance.taskId,
    };
