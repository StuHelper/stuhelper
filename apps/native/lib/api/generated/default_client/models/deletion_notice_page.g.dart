// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'deletion_notice_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeletionNoticePage _$DeletionNoticePageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return DeletionNoticePage(
    items: (json['items'] as List<dynamic>)
        .map((e) => DeletionNotice.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$DeletionNoticePageToJson(DeletionNoticePage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
