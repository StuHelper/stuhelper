// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'new_review.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NewReview _$NewReviewFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'assessment_method',
      'body',
      'disclosures',
      'enrollment_status',
      'grade',
      'kind',
      'ratings',
      'signed',
      'target_id',
      'target_kind',
      'teacher_ids',
      'term_id',
      'title',
    ],
    requiredKeys: const ['body', 'kind', 'target_id', 'target_kind'],
    disallowNullValues: const [
      'assessment_method',
      'body',
      'disclosures',
      'enrollment_status',
      'kind',
      'ratings',
      'signed',
      'target_id',
      'target_kind',
      'teacher_ids',
      'term_id',
      'title',
    ],
  );
  return NewReview(
    assessmentMethod: NewReview._read_assessmentMethod(
      json['assessment_method'],
    ),
    body: json['body'] as String,
    disclosures: NewReview._read_disclosures(json['disclosures']),
    enrollmentStatus: NewReview._read_enrollmentStatus(
      json['enrollment_status'],
    ),
    grade: !json.containsKey('grade')
        ? null
        : NewReview._read_grade(json['grade']),
    kind: NewReview._read_kind(json['kind']),
    ratings: json['ratings'] == null
        ? null
        : Ratings.fromJson(json['ratings'] as Map<String, dynamic>),
    signed: json['signed'] as bool?,
    targetId: json['target_id'] as String,
    targetKind: NewReview._read_targetKind(json['target_kind']),
    teacherIds: (json['teacher_ids'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    termId: json['term_id'] as String?,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$NewReviewToJson(NewReview instance) => <String, dynamic>{
  'assessment_method': ?NewReview._write_assessmentMethod(
    instance.assessmentMethod,
  ),
  'body': instance.body,
  'disclosures': ?NewReview._write_disclosures(instance.disclosures),
  'enrollment_status': ?NewReview._write_enrollmentStatus(
    instance.enrollmentStatus,
  ),
  if (instance.grade case final $value?)
    'grade': NewReview._write_grade($value),
  'kind': ?NewReview._write_kind(instance.kind),
  'ratings': ?instance.ratings?.toJson(),
  'signed': ?instance.signed,
  'target_id': instance.targetId,
  'target_kind': ?NewReview._write_targetKind(instance.targetKind),
  'teacher_ids': ?instance.teacherIds,
  'term_id': ?instance.termId,
  'title': ?instance.title,
};
