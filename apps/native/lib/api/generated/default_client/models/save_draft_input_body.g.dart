// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'save_draft_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SaveDraftInputBody _$SaveDraftInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'expected_draft_revision',
      'markdown',
      'rebase_revision_id',
      'slug',
      'summary',
      'title',
    ],
    requiredKeys: const ['expected_draft_revision'],
    disallowNullValues: const [
      'expected_draft_revision',
      'markdown',
      'rebase_revision_id',
      'slug',
      'summary',
      'title',
    ],
  );
  return SaveDraftInputBody(
    expectedDraftRevision: SaveDraftInputBody._read_expectedDraftRevision(
      json['expected_draft_revision'],
    ),
    markdown: json['markdown'] as String?,
    rebaseRevisionId: json['rebase_revision_id'] as String?,
    slug: json['slug'] as String?,
    summary: json['summary'] as String?,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$SaveDraftInputBodyToJson(
  SaveDraftInputBody instance,
) => <String, dynamic>{
  'expected_draft_revision': ?SaveDraftInputBody._write_expectedDraftRevision(
    instance.expectedDraftRevision,
  ),
  'markdown': ?instance.markdown,
  'rebase_revision_id': ?instance.rebaseRevisionId,
  'slug': ?instance.slug,
  'summary': ?instance.summary,
  'title': ?instance.title,
};
