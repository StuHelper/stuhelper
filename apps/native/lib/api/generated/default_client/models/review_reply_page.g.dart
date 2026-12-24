// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_reply_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewReplyPage _$ReviewReplyPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['focused_chain', 'items', 'next_cursor'],
    requiredKeys: const ['items', 'next_cursor'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return ReviewReplyPage(
    focusedChain: (json['focused_chain'] as List<dynamic>?)
        ?.map((e) => Review.fromJson(e as Map<String, dynamic>))
        .toList(),
    items: (json['items'] as List<dynamic>)
        .map((e) => Review.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String,
  );
}

Map<String, dynamic> _$ReviewReplyPageToJson(ReviewReplyPage instance) =>
    <String, dynamic>{
      'focused_chain': ?instance.focusedChain?.map((e) => e.toJson()).toList(),
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': instance.nextCursor,
    };
