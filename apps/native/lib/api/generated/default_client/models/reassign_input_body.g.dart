// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'reassign_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReassignInputBody _$ReassignInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'expected_revision',
      'reason',
      'target_id',
      'teacher_ids',
      'term_id',
    ],
    requiredKeys: const ['expected_revision', 'target_id'],
    disallowNullValues: const [
      'expected_revision',
      'reason',
      'target_id',
      'teacher_ids',
      'term_id',
    ],
  );
  return ReassignInputBody(
    expectedRevision: ReassignInputBody._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
    targetId: json['target_id'] as String,
    teacherIds: (json['teacher_ids'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    termId: json['term_id'] as String?,
  );
}

Map<String, dynamic> _$ReassignInputBodyToJson(ReassignInputBody instance) =>
    <String, dynamic>{
      'expected_revision': ?ReassignInputBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'reason': ?instance.reason,
      'target_id': instance.targetId,
      'teacher_ids': ?instance.teacherIds,
      'term_id': ?instance.termId,
    };
