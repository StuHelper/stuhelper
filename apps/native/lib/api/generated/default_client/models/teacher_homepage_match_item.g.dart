// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_match_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageMatchItem _$TeacherHomepageMatchItemFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'auto_teacher_id',
      'candidate_count',
      'candidates',
      'decision',
      'discipline',
      'fetched_at',
      'id',
      'match_reason',
      'name',
      'position',
      'present',
      'site_code',
      'site_id',
      'site_name',
      'source_key',
      'source_url',
      'unit',
    ],
    requiredKeys: const [
      'candidate_count',
      'candidates',
      'discipline',
      'fetched_at',
      'id',
      'match_reason',
      'name',
      'position',
      'present',
      'site_code',
      'site_id',
      'site_name',
      'source_key',
      'source_url',
      'unit',
    ],
    disallowNullValues: const [
      'auto_teacher_id',
      'candidate_count',
      'candidates',
      'decision',
      'discipline',
      'fetched_at',
      'id',
      'match_reason',
      'name',
      'position',
      'present',
      'site_code',
      'site_id',
      'site_name',
      'source_key',
      'source_url',
      'unit',
    ],
  );
  return TeacherHomepageMatchItem(
    autoTeacherId: json['auto_teacher_id'] as String?,
    candidateCount: TeacherHomepageMatchItem._read_candidateCount(
      json['candidate_count'],
    ),
    candidates: (json['candidates'] as List<dynamic>)
        .map((e) => MatchCandidate.fromJson(e as Map<String, dynamic>))
        .toList(),
    decision: json['decision'] == null
        ? null
        : MatchDecisionSummary.fromJson(
            json['decision'] as Map<String, dynamic>,
          ),
    discipline: json['discipline'] as String,
    fetchedAt: TeacherHomepageMatchItem._read_fetchedAt(json['fetched_at']),
    id: json['id'] as String,
    matchReason: json['match_reason'] as String,
    name: json['name'] as String,
    position: json['position'] as String,
    present: json['present'] as bool,
    siteCode: json['site_code'] as String,
    siteId: json['site_id'] as String,
    siteName: json['site_name'] as String,
    sourceKey: json['source_key'] as String,
    sourceUrl: json['source_url'] as String,
    unit: json['unit'] as String,
  );
}

Map<String, dynamic> _$TeacherHomepageMatchItemToJson(
  TeacherHomepageMatchItem instance,
) => <String, dynamic>{
  'auto_teacher_id': ?instance.autoTeacherId,
  'candidate_count': ?TeacherHomepageMatchItem._write_candidateCount(
    instance.candidateCount,
  ),
  'candidates': instance.candidates.map((e) => e.toJson()).toList(),
  'decision': ?instance.decision?.toJson(),
  'discipline': instance.discipline,
  'fetched_at': ?TeacherHomepageMatchItem._write_fetchedAt(instance.fetchedAt),
  'id': instance.id,
  'match_reason': instance.matchReason,
  'name': instance.name,
  'position': instance.position,
  'present': instance.present,
  'site_code': instance.siteCode,
  'site_id': instance.siteId,
  'site_name': instance.siteName,
  'source_key': instance.sourceKey,
  'source_url': instance.sourceUrl,
  'unit': instance.unit,
};
