// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_work.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiWork _$WikiWorkFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'decision_action',
      'draft_id',
      'draft_revision',
      'short_code',
      'submission_id',
      'title',
      'updated_at',
    ],
    requiredKeys: const [
      'decision_action',
      'short_code',
      'title',
      'updated_at',
    ],
    disallowNullValues: const [
      'decision_action',
      'draft_id',
      'draft_revision',
      'short_code',
      'submission_id',
      'title',
      'updated_at',
    ],
  );
  return WikiWork(
    decisionAction: json['decision_action'] as String,
    draftId: json['draft_id'] as String?,
    draftRevision: WikiWork._read_draftRevision(json['draft_revision']),
    shortCode: json['short_code'] as String,
    submissionId: json['submission_id'] as String?,
    title: json['title'] as String,
    updatedAt: WikiWork._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$WikiWorkToJson(WikiWork instance) => <String, dynamic>{
  'decision_action': instance.decisionAction,
  'draft_id': ?instance.draftId,
  'draft_revision': ?WikiWork._write_draftRevision(instance.draftRevision),
  'short_code': instance.shortCode,
  'submission_id': ?instance.submissionId,
  'title': instance.title,
  'updated_at': ?WikiWork._write_updatedAt(instance.updatedAt),
};
