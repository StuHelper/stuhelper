// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'ratings.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Ratings _$RatingsFromJson(Map<String, dynamic> json) {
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
  return Ratings(
    difficulty: Ratings._read_difficulty(json['difficulty']),
    grading: Ratings._read_grading(json['grading']),
    quality: Ratings._read_quality(json['quality']),
    recommendation: Ratings._read_recommendation(json['recommendation']),
    workload: Ratings._read_workload(json['workload']),
  );
}

Map<String, dynamic> _$RatingsToJson(Ratings instance) => <String, dynamic>{
  'difficulty': ?Ratings._write_difficulty(instance.difficulty),
  'grading': ?Ratings._write_grading(instance.grading),
  'quality': ?Ratings._write_quality(instance.quality),
  'recommendation': ?Ratings._write_recommendation(instance.recommendation),
  'workload': ?Ratings._write_workload(instance.workload),
};
