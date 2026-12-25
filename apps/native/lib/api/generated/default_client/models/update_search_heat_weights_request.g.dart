// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_search_heat_weights_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateSearchHeatWeightsRequest _$UpdateSearchHeatWeightsRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'expected_revision',
      'favorite_weight',
      'interaction_weight',
      'min_samples',
      'reason',
      'review_weight',
      'view_weight',
      'window_days',
    ],
    requiredKeys: const [
      'expected_revision',
      'favorite_weight',
      'interaction_weight',
      'min_samples',
      'review_weight',
      'view_weight',
      'window_days',
    ],
    disallowNullValues: const [
      'expected_revision',
      'favorite_weight',
      'interaction_weight',
      'min_samples',
      'reason',
      'review_weight',
      'view_weight',
      'window_days',
    ],
  );
  return UpdateSearchHeatWeightsRequest(
    expectedRevision: UpdateSearchHeatWeightsRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    favoriteWeight: json['favorite_weight'] as num,
    interactionWeight: json['interaction_weight'] as num,
    minSamples: UpdateSearchHeatWeightsRequest._read_minSamples(
      json['min_samples'],
    ),
    reason: json['reason'] as String?,
    reviewWeight: json['review_weight'] as num,
    viewWeight: json['view_weight'] as num,
    windowDays: UpdateSearchHeatWeightsRequest._read_windowDays(
      json['window_days'],
    ),
  );
}

Map<String, dynamic> _$UpdateSearchHeatWeightsRequestToJson(
  UpdateSearchHeatWeightsRequest instance,
) => <String, dynamic>{
  'expected_revision': ?UpdateSearchHeatWeightsRequest._write_expectedRevision(
    instance.expectedRevision,
  ),
  'favorite_weight': instance.favoriteWeight,
  'interaction_weight': instance.interactionWeight,
  'min_samples': ?UpdateSearchHeatWeightsRequest._write_minSamples(
    instance.minSamples,
  ),
  'reason': ?instance.reason,
  'review_weight': instance.reviewWeight,
  'view_weight': instance.viewWeight,
  'window_days': ?UpdateSearchHeatWeightsRequest._write_windowDays(
    instance.windowDays,
  ),
};
