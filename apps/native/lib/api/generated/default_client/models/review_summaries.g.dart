// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_summaries.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewSummaries _$ReviewSummariesFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items'],
  );
  return ReviewSummaries(
    items: (json['items'] as List<dynamic>)
        .map((e) => ReviewSummary.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$ReviewSummariesToJson(ReviewSummaries instance) =>
    <String, dynamic>{'items': instance.items.map((e) => e.toJson()).toList()};
