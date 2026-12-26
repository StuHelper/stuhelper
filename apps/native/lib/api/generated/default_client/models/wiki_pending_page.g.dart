// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_pending_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiPendingPage _$WikiPendingPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'id',
      'own_revision',
      'page_revision',
      'published_at',
      'revision_id',
      'section_id',
      'short_code',
      'title',
    ],
    requiredKeys: const [
      'campus',
      'id',
      'own_revision',
      'page_revision',
      'published_at',
      'revision_id',
      'section_id',
      'short_code',
      'title',
    ],
    disallowNullValues: const [
      'campus',
      'id',
      'own_revision',
      'page_revision',
      'published_at',
      'revision_id',
      'section_id',
      'short_code',
      'title',
    ],
  );
  return WikiPendingPage(
    campus: json['campus'] as String,
    id: json['id'] as String,
    ownRevision: json['own_revision'] as bool,
    pageRevision: WikiPendingPage._read_pageRevision(json['page_revision']),
    publishedAt: WikiPendingPage._read_publishedAt(json['published_at']),
    revisionId: json['revision_id'] as String,
    sectionId: json['section_id'] as String,
    shortCode: json['short_code'] as String,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$WikiPendingPageToJson(
  WikiPendingPage instance,
) => <String, dynamic>{
  'campus': instance.campus,
  'id': instance.id,
  'own_revision': instance.ownRevision,
  'page_revision': ?WikiPendingPage._write_pageRevision(instance.pageRevision),
  'published_at': ?WikiPendingPage._write_publishedAt(instance.publishedAt),
  'revision_id': instance.revisionId,
  'section_id': instance.sectionId,
  'short_code': instance.shortCode,
  'title': instance.title,
};
