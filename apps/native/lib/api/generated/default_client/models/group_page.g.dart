// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'group_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GroupPage _$GroupPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return GroupPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => Group.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$GroupPageToJson(GroupPage instance) => <String, dynamic>{
  'items': instance.items.map((e) => e.toJson()).toList(),
  'next_cursor': ?instance.nextCursor,
};
