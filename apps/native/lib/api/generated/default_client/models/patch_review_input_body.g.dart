// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'patch_review_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PatchReviewInputBody _$PatchReviewInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'assessment_method',
      'body',
      'clear_assessment',
      'clear_grade',
      'disclosures',
      'expected_revision',
      'grade',
      'ratings',
      'signed',
      'title',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'assessment_method',
      'body',
      'clear_assessment',
      'clear_grade',
      'disclosures',
      'expected_revision',
      'ratings',
      'signed',
      'title',
    ],
  );
  return PatchReviewInputBody(
    assessmentMethod: PatchReviewInputBody._read_assessmentMethod(
      json['assessment_method'],
    ),
    body: json['body'] as String?,
    clearAssessment: json['clear_assessment'] as bool?,
    clearGrade: json['clear_grade'] as bool?,
    disclosures: (json['disclosures'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    expectedRevision: PatchReviewInputBody._read_expectedRevision(
      json['expected_revision'],
    ),
    grade: !json.containsKey('grade')
        ? null
        : PatchReviewInputBody._read_grade(json['grade']),
    ratings: json['ratings'] == null
        ? null
        : Ratings.fromJson(json['ratings'] as Map<String, dynamic>),
    signed: json['signed'] as bool?,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$PatchReviewInputBodyToJson(
  PatchReviewInputBody instance,
) => <String, dynamic>{
  'assessment_method': ?PatchReviewInputBody._write_assessmentMethod(
    instance.assessmentMethod,
  ),
  'body': ?instance.body,
  'clear_assessment': ?instance.clearAssessment,
  'clear_grade': ?instance.clearGrade,
  'disclosures': ?instance.disclosures,
  'expected_revision': ?PatchReviewInputBody._write_expectedRevision(
    instance.expectedRevision,
  ),
  if (instance.grade case final $value?)
    'grade': PatchReviewInputBody._write_grade($value),
  'ratings': ?instance.ratings?.toJson(),
  'signed': ?instance.signed,
  'title': ?instance.title,
};
