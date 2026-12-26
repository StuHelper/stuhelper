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
      'enrollment_status',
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
      'enrollment_status',
      'ratings',
      'signed',
      'teacher_ids',
      'term_id',
      'title',
    ],
  );
  return DraftPayload(
    assessmentMethod: DraftPayload._read_assessmentMethod(
      json['assessment_method'],
    ),
    body: json['body'] as String?,
    disclosures: DraftPayload._read_disclosures(json['disclosures']),
    enrollmentStatus: DraftPayload._read_enrollmentStatus(
      json['enrollment_status'],
    ),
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
      'assessment_method': ?DraftPayload._write_assessmentMethod(
        instance.assessmentMethod,
      ),
      'body': ?instance.body,
      'disclosures': ?DraftPayload._write_disclosures(instance.disclosures),
      'enrollment_status': ?DraftPayload._write_enrollmentStatus(
        instance.enrollmentStatus,
      ),
      if (instance.grade case final $value?)
        'grade': DraftPayload._write_grade($value),
      'ratings': ?instance.ratings?.toJson(),
      'signed': ?instance.signed,
      'teacher_ids': ?instance.teacherIds,
      'term_id': ?instance.termId,
      'title': ?instance.title,
    };
