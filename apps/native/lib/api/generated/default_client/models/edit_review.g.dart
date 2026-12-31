// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'edit_review.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

EditReview _$EditReviewFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'assessment_method',
      'body',
      'clear_assessment',
      'clear_grade',
      'disclosures',
      'grade',
      'ratings',
      'signed',
      'title',
    ],
    disallowNullValues: const [
      'assessment_method',
      'body',
      'clear_assessment',
      'clear_grade',
      'disclosures',
      'ratings',
      'signed',
      'title',
    ],
  );
  return EditReview(
    assessmentMethod: EditReview._read_assessmentMethod(
      json['assessment_method'],
    ),
    body: json['body'] as String?,
    clearAssessment: json['clear_assessment'] as bool?,
    clearGrade: json['clear_grade'] as bool?,
    disclosures: EditReview._read_disclosures(json['disclosures']),
    grade: !json.containsKey('grade')
        ? null
        : EditReview._read_grade(json['grade']),
    ratings: json['ratings'] == null
        ? null
        : Ratings.fromJson(json['ratings'] as Map<String, dynamic>),
    signed: json['signed'] as bool?,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$EditReviewToJson(EditReview instance) =>
    <String, dynamic>{
      'assessment_method': ?EditReview._write_assessmentMethod(
        instance.assessmentMethod,
      ),
      'body': ?instance.body,
      'clear_assessment': ?instance.clearAssessment,
      'clear_grade': ?instance.clearGrade,
      'disclosures': ?EditReview._write_disclosures(instance.disclosures),
      if (instance.grade case final $value?)
        'grade': EditReview._write_grade($value),
      'ratings': ?instance.ratings?.toJson(),
      'signed': ?instance.signed,
      'title': ?instance.title,
    };
