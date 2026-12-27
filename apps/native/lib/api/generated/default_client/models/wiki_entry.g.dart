// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_entry.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiEntry _$WikiEntryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'id',
      'parent_id',
      'published_at',
      'section_id',
      'short_code',
      'slug',
      'sort_order',
      'title',
    ],
    requiredKeys: const [
      'campus',
      'id',
      'published_at',
      'section_id',
      'short_code',
      'slug',
      'sort_order',
      'title',
    ],
    disallowNullValues: const [
      'campus',
      'id',
      'parent_id',
      'published_at',
      'section_id',
      'short_code',
      'slug',
      'sort_order',
      'title',
    ],
  );
  return WikiEntry(
    campus: json['campus'] as String,
    id: json['id'] as String,
    parentId: json['parent_id'] as String?,
    publishedAt: WikiEntry._read_publishedAt(json['published_at']),
    sectionId: json['section_id'] as String,
    shortCode: json['short_code'] as String,
    slug: json['slug'] as String,
    sortOrder: WikiEntry._read_sortOrder(json['sort_order']),
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$WikiEntryToJson(WikiEntry instance) => <String, dynamic>{
  'campus': instance.campus,
  'id': instance.id,
  'parent_id': ?instance.parentId,
  'published_at': ?WikiEntry._write_publishedAt(instance.publishedAt),
  'section_id': instance.sectionId,
  'short_code': instance.shortCode,
  'slug': instance.slug,
  'sort_order': ?WikiEntry._write_sortOrder(instance.sortOrder),
  'title': instance.title,
};
