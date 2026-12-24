// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'open_group_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OpenGroupPage _$OpenGroupPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return OpenGroupPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => OpenGroup.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$OpenGroupPageToJson(OpenGroupPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
