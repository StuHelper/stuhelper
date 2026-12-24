// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_trend.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewTrend _$ReviewTrendFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['averages', 'review_count', 'term_id', 'term_name'],
    requiredKeys: const ['averages', 'review_count', 'term_id', 'term_name'],
    disallowNullValues: const [
      'averages',
      'review_count',
      'term_id',
      'term_name',
    ],
  );
  return ReviewTrend(
    averages: DimensionsFloat64.fromJson(
      json['averages'] as Map<String, dynamic>,
    ),
    reviewCount: ReviewTrend._read_reviewCount(json['review_count']),
    termId: json['term_id'] as String,
    termName: json['term_name'] as String,
  );
}

Map<String, dynamic> _$ReviewTrendToJson(ReviewTrend instance) =>
    <String, dynamic>{
      'averages': instance.averages.toJson(),
      'review_count': ?ReviewTrend._write_reviewCount(instance.reviewCount),
      'term_id': instance.termId,
      'term_name': instance.termName,
    };
