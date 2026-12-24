// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'task_ref.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TaskRef _$TaskRefFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'id'],
    requiredKeys: const ['expected_revision', 'id'],
    disallowNullValues: const ['expected_revision', 'id'],
  );
  return TaskRef(
    expectedRevision: TaskRef._read_expectedRevision(json['expected_revision']),
    id: json['id'] as String,
  );
}

Map<String, dynamic> _$TaskRefToJson(TaskRef instance) => <String, dynamic>{
  'expected_revision': ?TaskRef._write_expectedRevision(
    instance.expectedRevision,
  ),
  'id': instance.id,
};
