// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'open_review_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OpenReviewPage _$OpenReviewPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return OpenReviewPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => OpenReview.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$OpenReviewPageToJson(OpenReviewPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
