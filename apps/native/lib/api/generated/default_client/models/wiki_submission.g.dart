// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_submission.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiSubmission _$WikiSubmissionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'base_revision_id',
      'decision_action',
      'id',
      'image_ids',
      'images',
      'markdown',
      'page_id',
      'page_revision',
      'short_code',
      'slug',
      'state',
      'submitted_at',
      'summary',
      'task_id',
      'ticket_no',
      'title',
    ],
    requiredKeys: const [
      'base_revision_id',
      'decision_action',
      'id',
      'page_id',
      'page_revision',
      'short_code',
      'state',
      'submitted_at',
      'task_id',
      'ticket_no',
    ],
    disallowNullValues: const [
      'decision_action',
      'id',
      'markdown',
      'page_id',
      'page_revision',
      'short_code',
      'slug',
      'state',
      'submitted_at',
      'summary',
      'task_id',
      'ticket_no',
      'title',
    ],
  );
  return WikiSubmission(
    baseRevisionId: json['base_revision_id'] as String?,
    decisionAction: json['decision_action'] as String,
    id: json['id'] as String,
    imageIds: (json['image_ids'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    images: (json['images'] as List<dynamic>?)
        ?.map((e) => WikiPreviewImage.fromJson(e as Map<String, dynamic>))
        .toList(),
    markdown: json['markdown'] as String?,
    pageId: json['page_id'] as String,
    pageRevision: WikiSubmission._read_pageRevision(json['page_revision']),
    shortCode: json['short_code'] as String,
    slug: json['slug'] as String?,
    state: json['state'] as String,
    submittedAt: WikiSubmission._read_submittedAt(json['submitted_at']),
    summary: json['summary'] as String?,
    taskId: json['task_id'] as String,
    ticketNo: json['ticket_no'] as String,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$WikiSubmissionToJson(
  WikiSubmission instance,
) => <String, dynamic>{
  'base_revision_id': instance.baseRevisionId,
  'decision_action': instance.decisionAction,
  'id': instance.id,
  'image_ids': ?instance.imageIds,
  'images': ?instance.images?.map((e) => e.toJson()).toList(),
  'markdown': ?instance.markdown,
  'page_id': instance.pageId,
  'page_revision': ?WikiSubmission._write_pageRevision(instance.pageRevision),
  'short_code': instance.shortCode,
  'slug': ?instance.slug,
  'state': instance.state,
  'submitted_at': ?WikiSubmission._write_submittedAt(instance.submittedAt),
  'summary': ?instance.summary,
  'task_id': instance.taskId,
  'ticket_no': instance.ticketNo,
  'title': ?instance.title,
};
