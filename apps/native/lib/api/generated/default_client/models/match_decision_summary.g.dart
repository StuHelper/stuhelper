// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'match_decision_summary.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MatchDecisionSummary _$MatchDecisionSummaryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'action',
      'reason',
      'revision',
      'teacher_id',
      'teacher_name',
      'teacher_short_code',
      'updated_at',
    ],
    requiredKeys: const ['action', 'reason', 'revision', 'updated_at'],
    disallowNullValues: const [
      'action',
      'reason',
      'revision',
      'teacher_id',
      'teacher_name',
      'teacher_short_code',
      'updated_at',
    ],
  );
  return MatchDecisionSummary(
    action: MatchDecisionSummary._read_action(json['action']),
    reason: json['reason'] as String,
    revision: MatchDecisionSummary._read_revision(json['revision']),
    teacherId: json['teacher_id'] as String?,
    teacherName: json['teacher_name'] as String?,
    teacherShortCode: json['teacher_short_code'] as String?,
    updatedAt: MatchDecisionSummary._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$MatchDecisionSummaryToJson(
  MatchDecisionSummary instance,
) => <String, dynamic>{
  'action': ?MatchDecisionSummary._write_action(instance.action),
  'reason': instance.reason,
  'revision': ?MatchDecisionSummary._write_revision(instance.revision),
  'teacher_id': ?instance.teacherId,
  'teacher_name': ?instance.teacherName,
  'teacher_short_code': ?instance.teacherShortCode,
  'updated_at': ?MatchDecisionSummary._write_updatedAt(instance.updatedAt),
};
