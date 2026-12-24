// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_votes_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewVotesPage _$ReviewVotesPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return ReviewVotesPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => MyReviewVote.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$ReviewVotesPageToJson(ReviewVotesPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
