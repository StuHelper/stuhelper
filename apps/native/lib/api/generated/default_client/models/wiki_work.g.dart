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
      'short_code',
      'submission_id',
    ],
    requiredKeys: const ['decision_action', 'short_code'],
    disallowNullValues: const [
      'decision_action',
      'draft_id',
      'short_code',
      'submission_id',
    ],
  );
  return WikiWork(
    decisionAction: json['decision_action'] as String,
    draftId: json['draft_id'] as String?,
    shortCode: json['short_code'] as String,
    submissionId: json['submission_id'] as String?,
  );
}

Map<String, dynamic> _$WikiWorkToJson(WikiWork instance) => <String, dynamic>{
  'decision_action': instance.decisionAction,
  'draft_id': ?instance.draftId,
  'short_code': instance.shortCode,
  'submission_id': ?instance.submissionId,
};
