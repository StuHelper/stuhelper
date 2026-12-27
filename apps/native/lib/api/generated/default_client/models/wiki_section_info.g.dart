// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_section_info.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiSectionInfo _$WikiSectionInfoFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'hidden_count',
      'id',
      'names',
      'nav_group',
      'new_count',
      'page_count',
      'published_count',
      'removed_count',
      'revision',
      'slug',
      'sort_order',
      'status',
    ],
    requiredKeys: const [
      'hidden_count',
      'id',
      'names',
      'nav_group',
      'new_count',
      'page_count',
      'published_count',
      'removed_count',
      'revision',
      'slug',
      'sort_order',
      'status',
    ],
    disallowNullValues: const [
      'hidden_count',
      'id',
      'names',
      'nav_group',
      'new_count',
      'page_count',
      'published_count',
      'removed_count',
      'revision',
      'slug',
      'sort_order',
      'status',
    ],
  );
  return WikiSectionInfo(
    hiddenCount: WikiSectionInfo._read_hiddenCount(json['hidden_count']),
    id: json['id'] as String,
    names: Map<String, String>.from(json['names'] as Map),
    navGroup: json['nav_group'] as String,
    newCount: WikiSectionInfo._read_newCount(json['new_count']),
    pageCount: WikiSectionInfo._read_pageCount(json['page_count']),
    publishedCount: WikiSectionInfo._read_publishedCount(
      json['published_count'],
    ),
    removedCount: WikiSectionInfo._read_removedCount(json['removed_count']),
    revision: WikiSectionInfo._read_revision(json['revision']),
    slug: json['slug'] as String,
    sortOrder: WikiSectionInfo._read_sortOrder(json['sort_order']),
    status: WikiSectionInfo._read_status(json['status']),
  );
}

Map<String, dynamic> _$WikiSectionInfoToJson(
  WikiSectionInfo instance,
) => <String, dynamic>{
  'hidden_count': ?WikiSectionInfo._write_hiddenCount(instance.hiddenCount),
  'id': instance.id,
  'names': instance.names,
  'nav_group': instance.navGroup,
  'new_count': ?WikiSectionInfo._write_newCount(instance.newCount),
  'page_count': ?WikiSectionInfo._write_pageCount(instance.pageCount),
  'published_count': ?WikiSectionInfo._write_publishedCount(
    instance.publishedCount,
  ),
  'removed_count': ?WikiSectionInfo._write_removedCount(instance.removedCount),
  'revision': ?WikiSectionInfo._write_revision(instance.revision),
  'slug': instance.slug,
  'sort_order': ?WikiSectionInfo._write_sortOrder(instance.sortOrder),
  'status': ?WikiSectionInfo._write_status(instance.status),
};
