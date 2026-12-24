// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Page _$PageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['cursor', 'items'],
    requiredKeys: const ['cursor', 'items'],
    disallowNullValues: const ['cursor'],
  );
  return Page(
    cursor: json['cursor'] as String,
    items: (json['items'] as List<dynamic>?)
        ?.map((e) => AuditEntry.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$PageToJson(Page instance) => <String, dynamic>{
  'cursor': instance.cursor,
  'items': instance.items?.map((e) => e.toJson()).toList(),
};
