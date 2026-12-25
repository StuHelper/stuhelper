// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'search_heat_settings.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SearchHeatSettings _$SearchHeatSettingsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'favorite_weight',
      'interaction_weight',
      'min_samples',
      'review_weight',
      'revision',
      'updated_at',
      'view_weight',
      'window_days',
    ],
    requiredKeys: const [
      'favorite_weight',
      'interaction_weight',
      'min_samples',
      'review_weight',
      'revision',
      'updated_at',
      'view_weight',
      'window_days',
    ],
    disallowNullValues: const [
      'favorite_weight',
      'interaction_weight',
      'min_samples',
      'review_weight',
      'revision',
      'updated_at',
      'view_weight',
      'window_days',
    ],
  );
  return SearchHeatSettings(
    favoriteWeight: json['favorite_weight'] as num,
    interactionWeight: json['interaction_weight'] as num,
    minSamples: SearchHeatSettings._read_minSamples(json['min_samples']),
    reviewWeight: json['review_weight'] as num,
    revision: SearchHeatSettings._read_revision(json['revision']),
    updatedAt: SearchHeatSettings._read_updatedAt(json['updated_at']),
    viewWeight: json['view_weight'] as num,
    windowDays: SearchHeatSettings._read_windowDays(json['window_days']),
  );
}

Map<String, dynamic> _$SearchHeatSettingsToJson(SearchHeatSettings instance) =>
    <String, dynamic>{
      'favorite_weight': instance.favoriteWeight,
      'interaction_weight': instance.interactionWeight,
      'min_samples': ?SearchHeatSettings._write_minSamples(instance.minSamples),
      'review_weight': instance.reviewWeight,
      'revision': ?SearchHeatSettings._write_revision(instance.revision),
      'updated_at': ?SearchHeatSettings._write_updatedAt(instance.updatedAt),
      'view_weight': instance.viewWeight,
      'window_days': ?SearchHeatSettings._write_windowDays(instance.windowDays),
    };
