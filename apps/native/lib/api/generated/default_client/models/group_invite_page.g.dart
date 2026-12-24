// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'group_invite_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GroupInvitePage _$GroupInvitePageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return GroupInvitePage(
    items: (json['items'] as List<dynamic>)
        .map((e) => GroupInvite.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$GroupInvitePageToJson(GroupInvitePage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
