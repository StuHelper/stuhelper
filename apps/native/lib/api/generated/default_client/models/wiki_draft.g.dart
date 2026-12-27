// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_draft.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiDraft _$WikiDraftFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'base_revision_id',
      'expires_at',
      'id',
      'images',
      'markdown',
      'page_id',
      'page_revision',
      'revision',
      'short_code',
      'slug',
      'summary',
      'title',
      'updated_at',
    ],
    requiredKeys: const [
      'base_revision_id',
      'expires_at',
      'id',
      'page_id',
      'page_revision',
      'revision',
      'short_code',
      'updated_at',
    ],
    disallowNullValues: const [
      'expires_at',
      'id',
      'markdown',
      'page_id',
      'page_revision',
      'revision',
      'short_code',
      'slug',
      'summary',
      'title',
      'updated_at',
    ],
  );
  return WikiDraft(
    baseRevisionId: json['base_revision_id'] as String?,
    expiresAt: WikiDraft._read_expiresAt(json['expires_at']),
    id: json['id'] as String,
    images: (json['images'] as List<dynamic>?)
        ?.map((e) => WikiPreviewImage.fromJson(e as Map<String, dynamic>))
        .toList(),
    markdown: json['markdown'] as String?,
    pageId: json['page_id'] as String,
    pageRevision: WikiDraft._read_pageRevision(json['page_revision']),
    revision: WikiDraft._read_revision(json['revision']),
    shortCode: json['short_code'] as String,
    slug: json['slug'] as String?,
    summary: json['summary'] as String?,
    title: json['title'] as String?,
    updatedAt: WikiDraft._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$WikiDraftToJson(WikiDraft instance) => <String, dynamic>{
  'base_revision_id': instance.baseRevisionId,
  'expires_at': ?WikiDraft._write_expiresAt(instance.expiresAt),
  'id': instance.id,
  'images': ?instance.images?.map((e) => e.toJson()).toList(),
  'markdown': ?instance.markdown,
  'page_id': instance.pageId,
  'page_revision': ?WikiDraft._write_pageRevision(instance.pageRevision),
  'revision': ?WikiDraft._write_revision(instance.revision),
  'short_code': instance.shortCode,
  'slug': ?instance.slug,
  'summary': ?instance.summary,
  'title': ?instance.title,
  'updated_at': ?WikiDraft._write_updatedAt(instance.updatedAt),
};
