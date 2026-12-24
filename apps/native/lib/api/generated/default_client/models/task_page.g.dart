// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'task_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TaskPage _$TaskPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_id'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_id'],
  );
  return TaskPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => Task.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextId: json['next_id'] as String?,
  );
}

Map<String, dynamic> _$TaskPageToJson(TaskPage instance) => <String, dynamic>{
  'items': instance.items.map((e) => e.toJson()).toList(),
  'next_id': ?instance.nextId,
};
