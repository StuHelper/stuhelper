// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'draft_payload.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DraftPayload _$DraftPayloadFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'assessment_method',
      'body',
      'disclosures',
      'grade',
      'ratings',
      'signed',
      'teacher_ids',
      'term_id',
      'title',
    ],
    disallowNullValues: const [
      'assessment_method',
      'body',
      'disclosures',
      'ratings',
      'signed',
      'teacher_ids',
      'term_id',
      'title',
    ],
  );
  return DraftPayload(
    assessmentMethod: json['assessment_method'] as String?,
    body: json['body'] as String?,
    disclosures: (json['disclosures'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    grade: !json.containsKey('grade')
        ? null
        : DraftPayload._read_grade(json['grade']),
    ratings: json['ratings'] == null
        ? null
        : DraftRatings.fromJson(json['ratings'] as Map<String, dynamic>),
    signed: json['signed'] as bool?,
    teacherIds: (json['teacher_ids'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    termId: json['term_id'] as String?,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$DraftPayloadToJson(DraftPayload instance) =>
    <String, dynamic>{
      'assessment_method': ?instance.assessmentMethod,
      'body': ?instance.body,
      'disclosures': ?instance.disclosures,
      if (instance.grade case final $value?)
        'grade': DraftPayload._write_grade($value),
      'ratings': ?instance.ratings?.toJson(),
      'signed': ?instance.signed,
      'teacher_ids': ?instance.teacherIds,
      'term_id': ?instance.termId,
      'title': ?instance.title,
    };
