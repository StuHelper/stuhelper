// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_history_entry.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewHistoryEntry _$ReviewHistoryEntryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'assessment_method',
      'body',
      'change_origin',
      'created_at',
      'disclosures',
      'grade',
      'ratings',
      'review_id',
      'revision',
      'signed',
      'state',
      'target_id',
      'teacher_ids',
      'term_id',
      'title',
    ],
    requiredKeys: const [
      'assessment_method',
      'body',
      'change_origin',
      'created_at',
      'disclosures',
      'review_id',
      'revision',
      'signed',
      'state',
      'teacher_ids',
      'title',
    ],
    disallowNullValues: const [
      'assessment_method',
      'body',
      'change_origin',
      'created_at',
      'disclosures',
      'ratings',
      'review_id',
      'revision',
      'signed',
      'state',
      'target_id',
      'teacher_ids',
      'term_id',
      'title',
    ],
  );
  return ReviewHistoryEntry(
    assessmentMethod: json['assessment_method'] as String,
    body: json['body'] as String,
    changeOrigin: ReviewHistoryEntry._read_changeOrigin(json['change_origin']),
    createdAt: ReviewHistoryEntry._read_createdAt(json['created_at']),
    disclosures: (json['disclosures'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    grade: !json.containsKey('grade')
        ? null
        : ReviewHistoryEntry._read_grade(json['grade']),
    ratings: json['ratings'] == null
        ? null
        : Ratings.fromJson(json['ratings'] as Map<String, dynamic>),
    reviewId: json['review_id'] as String,
    revision: ReviewHistoryEntry._read_revision(json['revision']),
    signed: json['signed'] as bool,
    state: json['state'] as String,
    targetId: json['target_id'] as String?,
    teacherIds: (json['teacher_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    termId: json['term_id'] as String?,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$ReviewHistoryEntryToJson(ReviewHistoryEntry instance) =>
    <String, dynamic>{
      'assessment_method': instance.assessmentMethod,
      'body': instance.body,
      'change_origin': ?ReviewHistoryEntry._write_changeOrigin(
        instance.changeOrigin,
      ),
      'created_at': ?ReviewHistoryEntry._write_createdAt(instance.createdAt),
      'disclosures': instance.disclosures,
      if (instance.grade case final $value?)
        'grade': ReviewHistoryEntry._write_grade($value),
      'ratings': ?instance.ratings?.toJson(),
      'review_id': instance.reviewId,
      'revision': ?ReviewHistoryEntry._write_revision(instance.revision),
      'signed': instance.signed,
      'state': instance.state,
      'target_id': ?instance.targetId,
      'teacher_ids': instance.teacherIds,
      'term_id': ?instance.termId,
      'title': instance.title,
    };
