// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'group_announcement_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GroupAnnouncementPage _$GroupAnnouncementPageFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return GroupAnnouncementPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => GroupAnnouncement.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$GroupAnnouncementPageToJson(
  GroupAnnouncementPage instance,
) => <String, dynamic>{
  'items': instance.items.map((e) => e.toJson()).toList(),
  'next_cursor': ?instance.nextCursor,
};
