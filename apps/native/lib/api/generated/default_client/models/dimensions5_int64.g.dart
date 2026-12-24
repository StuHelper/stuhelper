// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'dimensions5_int64.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Dimensions5Int64 _$Dimensions5Int64FromJson(Map<String, dynamic> json) {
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
  return Dimensions5Int64(
    difficulty: Dimensions5Int64._read_difficulty(json['difficulty']),
    grading: Dimensions5Int64._read_grading(json['grading']),
    quality: Dimensions5Int64._read_quality(json['quality']),
    recommendation: Dimensions5Int64._read_recommendation(
      json['recommendation'],
    ),
    workload: Dimensions5Int64._read_workload(json['workload']),
  );
}

Map<String, dynamic> _$Dimensions5Int64ToJson(Dimensions5Int64 instance) =>
    <String, dynamic>{
      'difficulty': ?Dimensions5Int64._write_difficulty(instance.difficulty),
      'grading': ?Dimensions5Int64._write_grading(instance.grading),
      'quality': ?Dimensions5Int64._write_quality(instance.quality),
      'recommendation': ?Dimensions5Int64._write_recommendation(
        instance.recommendation,
      ),
      'workload': ?Dimensions5Int64._write_workload(instance.workload),
    };
