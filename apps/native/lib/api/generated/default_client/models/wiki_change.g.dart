// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_change.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiChange _$WikiChangeFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'page_revision',
      'revision_id',
      'state',
      'submission_id',
      'task_id',
    ],
    requiredKeys: const ['page_revision', 'state'],
    disallowNullValues: const [
      'page_revision',
      'revision_id',
      'state',
      'submission_id',
      'task_id',
    ],
  );
  return WikiChange(
    pageRevision: WikiChange._read_pageRevision(json['page_revision']),
    revisionId: json['revision_id'] as String?,
    state: WikiChange._read_state(json['state']),
    submissionId: json['submission_id'] as String?,
    taskId: json['task_id'] as String?,
  );
}

Map<String, dynamic> _$WikiChangeToJson(WikiChange instance) =>
    <String, dynamic>{
      'page_revision': ?WikiChange._write_pageRevision(instance.pageRevision),
      'revision_id': ?instance.revisionId,
      'state': ?WikiChange._write_state(instance.state),
      'submission_id': ?instance.submissionId,
      'task_id': ?instance.taskId,
    };
