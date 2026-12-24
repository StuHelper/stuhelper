// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'decision_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DecisionPage _$DecisionPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_id'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_id'],
  );
  return DecisionPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => ReviewDecision.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextId: json['next_id'] as String?,
  );
}

Map<String, dynamic> _$DecisionPageToJson(DecisionPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_id': ?instance.nextId,
    };
