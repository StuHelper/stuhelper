// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_draft_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewDraftPage _$ReviewDraftPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return ReviewDraftPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => ReviewDraft.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$ReviewDraftPageToJson(ReviewDraftPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
