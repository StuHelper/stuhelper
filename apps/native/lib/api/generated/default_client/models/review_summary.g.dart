// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_summary.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewSummary _$ReviewSummaryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'assessment_methods',
      'averages',
      'distribution',
      'recommendation',
      'review_count',
      'target_id',
      'target_kind',
      'terms',
    ],
    requiredKeys: const [
      'assessment_methods',
      'averages',
      'distribution',
      'recommendation',
      'review_count',
      'target_id',
      'target_kind',
      'terms',
    ],
    disallowNullValues: const [
      'assessment_methods',
      'averages',
      'distribution',
      'recommendation',
      'review_count',
      'target_id',
      'target_kind',
      'terms',
    ],
  );
  return ReviewSummary(
    assessmentMethods: ReviewSummary._read_assessmentMethods(
      json['assessment_methods'],
    ),
    averages: DimensionsFloat64.fromJson(
      json['averages'] as Map<String, dynamic>,
    ),
    distribution: Dimensions5Int64.fromJson(
      json['distribution'] as Map<String, dynamic>,
    ),
    recommendation: ReviewSummary._read_recommendation(json['recommendation']),
    reviewCount: ReviewSummary._read_reviewCount(json['review_count']),
    targetId: json['target_id'] as String,
    targetKind: ReviewSummary._read_targetKind(json['target_kind']),
    terms: (json['terms'] as List<dynamic>)
        .map((e) => ReviewTrend.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$ReviewSummaryToJson(ReviewSummary instance) =>
    <String, dynamic>{
      'assessment_methods': ?ReviewSummary._write_assessmentMethods(
        instance.assessmentMethods,
      ),
      'averages': instance.averages.toJson(),
      'distribution': instance.distribution.toJson(),
      'recommendation': ?ReviewSummary._write_recommendation(
        instance.recommendation,
      ),
      'review_count': ?ReviewSummary._write_reviewCount(instance.reviewCount),
      'target_id': instance.targetId,
      'target_kind': ?ReviewSummary._write_targetKind(instance.targetKind),
      'terms': instance.terms.map((e) => e.toJson()).toList(),
    };
