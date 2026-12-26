// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'action_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ActionResult _$ActionResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['append_id', 'revision', 'state', 'task_id'],
    requiredKeys: const ['revision', 'state'],
    disallowNullValues: const ['append_id', 'revision', 'state', 'task_id'],
  );
  return ActionResult(
    appendId: json['append_id'] as String?,
    revision: ActionResult._read_revision(json['revision']),
    state: json['state'] as String,
    taskId: json['task_id'] as String?,
  );
}

Map<String, dynamic> _$ActionResultToJson(ActionResult instance) =>
    <String, dynamic>{
      'append_id': ?instance.appendId,
      'revision': ?ActionResult._write_revision(instance.revision),
      'state': instance.state,
      'task_id': ?instance.taskId,
    };
