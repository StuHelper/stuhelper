// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewPage _$ReviewPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items', 'next_cursor'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return ReviewPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => Review.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String,
  );
}

Map<String, dynamic> _$ReviewPageToJson(ReviewPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': instance.nextCursor,
    };
