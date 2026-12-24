// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'group_member_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GroupMemberPage _$GroupMemberPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return GroupMemberPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => GroupMember.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$GroupMemberPageToJson(GroupMemberPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
