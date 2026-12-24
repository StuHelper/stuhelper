// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'batch_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

BatchInputBody _$BatchInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['action', 'category', 'items', 'reason'],
    requiredKeys: const ['action', 'items'],
    disallowNullValues: const ['action', 'category', 'items', 'reason'],
  );
  return BatchInputBody(
    action: BatchInputBody._read_action(json['action']),
    category: json['category'] as String?,
    items: (json['items'] as List<dynamic>)
        .map((e) => TaskRef.fromJson(e as Map<String, dynamic>))
        .toList(),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$BatchInputBodyToJson(BatchInputBody instance) =>
    <String, dynamic>{
      'action': ?BatchInputBody._write_action(instance.action),
      'category': ?instance.category,
      'items': instance.items.map((e) => e.toJson()).toList(),
      'reason': ?instance.reason,
    };
