// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'resources_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ResourcesPage _$ResourcesPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return ResourcesPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => Resource.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$ResourcesPageToJson(ResourcesPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
