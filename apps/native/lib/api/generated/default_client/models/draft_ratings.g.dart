// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'draft_ratings.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DraftRatings _$DraftRatingsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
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
  return DraftRatings(
    difficulty: DraftRatings._read_difficulty(json['difficulty']),
    grading: DraftRatings._read_grading(json['grading']),
    quality: DraftRatings._read_quality(json['quality']),
    recommendation: DraftRatings._read_recommendation(json['recommendation']),
    workload: DraftRatings._read_workload(json['workload']),
  );
}

Map<String, dynamic> _$DraftRatingsToJson(DraftRatings instance) =>
    <String, dynamic>{
      'difficulty': ?DraftRatings._write_difficulty(instance.difficulty),
      'grading': ?DraftRatings._write_grading(instance.grading),
      'quality': ?DraftRatings._write_quality(instance.quality),
      'recommendation': ?DraftRatings._write_recommendation(
        instance.recommendation,
      ),
      'workload': ?DraftRatings._write_workload(instance.workload),
    };
