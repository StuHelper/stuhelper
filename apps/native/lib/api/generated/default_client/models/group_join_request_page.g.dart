// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'group_join_request_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GroupJoinRequestPage _$GroupJoinRequestPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return GroupJoinRequestPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => GroupJoinRequest.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$GroupJoinRequestPageToJson(
  GroupJoinRequestPage instance,
) => <String, dynamic>{
  'items': instance.items.map((e) => e.toJson()).toList(),
  'next_cursor': ?instance.nextCursor,
};
