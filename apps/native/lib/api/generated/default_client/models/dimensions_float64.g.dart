// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'dimensions_float64.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DimensionsFloat64 _$DimensionsFloat64FromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'difficulty',
      'grading',
      'quality',
      'recommendation',
      'workload',
    ],
    requiredKeys: const [
      'difficulty',
      'grading',
      'quality',
      'recommendation',
      'workload',
    ],
    disallowNullValues: const [
      'difficulty',
      'grading',
      'quality',
      'recommendation',
      'workload',
    ],
  );
  return DimensionsFloat64(
    difficulty: json['difficulty'] as num,
    grading: json['grading'] as num,
    quality: json['quality'] as num,
    recommendation: json['recommendation'] as num,
    workload: json['workload'] as num,
  );
}

Map<String, dynamic> _$DimensionsFloat64ToJson(DimensionsFloat64 instance) =>
    <String, dynamic>{
      'difficulty': instance.difficulty,
      'grading': instance.grading,
      'quality': instance.quality,
      'recommendation': instance.recommendation,
      'workload': instance.workload,
    };
