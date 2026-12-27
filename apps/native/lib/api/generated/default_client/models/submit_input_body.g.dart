// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'submit_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SubmitInputBody _$SubmitInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'base_revision_id',
      'draft_id',
      'expected_draft_revision',
      'expected_page_revision',
      'markdown',
      'request_review',
      'slug',
      'summary',
      'title',
    ],
    requiredKeys: const ['base_revision_id', 'expected_page_revision'],
    disallowNullValues: const [
      'draft_id',
      'expected_draft_revision',
      'expected_page_revision',
      'markdown',
      'request_review',
      'slug',
      'summary',
      'title',
    ],
  );
  return SubmitInputBody(
    baseRevisionId: json['base_revision_id'] as String?,
    draftId: json['draft_id'] as String?,
    expectedDraftRevision: SubmitInputBody._read_expectedDraftRevision(
      json['expected_draft_revision'],
    ),
    expectedPageRevision: SubmitInputBody._read_expectedPageRevision(
      json['expected_page_revision'],
    ),
    markdown: json['markdown'] as String?,
    requestReview: json['request_review'] as bool?,
    slug: json['slug'] as String?,
    summary: json['summary'] as String?,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$SubmitInputBodyToJson(SubmitInputBody instance) =>
    <String, dynamic>{
      'base_revision_id': instance.baseRevisionId,
      'draft_id': ?instance.draftId,
      'expected_draft_revision': ?SubmitInputBody._write_expectedDraftRevision(
        instance.expectedDraftRevision,
      ),
      'expected_page_revision': ?SubmitInputBody._write_expectedPageRevision(
        instance.expectedPageRevision,
      ),
      'markdown': ?instance.markdown,
      'request_review': ?instance.requestReview,
      'slug': ?instance.slug,
      'summary': ?instance.summary,
      'title': ?instance.title,
    };
