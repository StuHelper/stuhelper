// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_version_detail.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiVersionDetail _$WikiVersionDetailFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'added_lines',
      'author',
      'checked',
      'id',
      'images',
      'markdown',
      'nodes',
      'origin',
      'published_at',
      'removed_lines',
      'resolved_links',
      'rollback_of',
      'slug',
      'summary',
      'title',
      'toc',
      'version_no',
    ],
    requiredKeys: const [
      'author',
      'checked',
      'id',
      'images',
      'markdown',
      'nodes',
      'origin',
      'published_at',
      'resolved_links',
      'slug',
      'summary',
      'title',
      'toc',
      'version_no',
    ],
    disallowNullValues: const [
      'added_lines',
      'checked',
      'id',
      'images',
      'markdown',
      'nodes',
      'origin',
      'published_at',
      'removed_lines',
      'resolved_links',
      'rollback_of',
      'slug',
      'summary',
      'title',
      'toc',
      'version_no',
    ],
  );
  return WikiVersionDetail(
    addedLines: WikiVersionDetail._read_addedLines(json['added_lines']),
    author: json['author'] == null
        ? null
        : WikiAuthor.fromJson(json['author'] as Map<String, dynamic>),
    checked: json['checked'] as bool,
    id: json['id'] as String,
    images: (json['images'] as List<dynamic>)
        .map((e) => WikiImage.fromJson(e as Map<String, dynamic>))
        .toList(),
    markdown: json['markdown'] as String,
    nodes: (json['nodes'] as List<dynamic>)
        .map((e) => WikiNode.fromJson(e as Map<String, dynamic>))
        .toList(),
    origin: json['origin'] as String,
    publishedAt: WikiVersionDetail._read_publishedAt(json['published_at']),
    removedLines: WikiVersionDetail._read_removedLines(json['removed_lines']),
    resolvedLinks: (json['resolved_links'] as List<dynamic>)
        .map((e) => WikiResolvedLink.fromJson(e as Map<String, dynamic>))
        .toList(),
    rollbackOf: json['rollback_of'] as String?,
    slug: json['slug'] as String,
    summary: json['summary'] as String,
    title: json['title'] as String,
    toc: (json['toc'] as List<dynamic>)
        .map((e) => WikiHeading.fromJson(e as Map<String, dynamic>))
        .toList(),
    versionNo: WikiVersionDetail._read_versionNo(json['version_no']),
  );
}

Map<String, dynamic> _$WikiVersionDetailToJson(
  WikiVersionDetail instance,
) => <String, dynamic>{
  'added_lines': ?WikiVersionDetail._write_addedLines(instance.addedLines),
  'author': instance.author?.toJson(),
  'checked': instance.checked,
  'id': instance.id,
  'images': instance.images.map((e) => e.toJson()).toList(),
  'markdown': instance.markdown,
  'nodes': instance.nodes.map((e) => e.toJson()).toList(),
  'origin': instance.origin,
  'published_at': ?WikiVersionDetail._write_publishedAt(instance.publishedAt),
  'removed_lines': ?WikiVersionDetail._write_removedLines(
    instance.removedLines,
  ),
  'resolved_links': instance.resolvedLinks.map((e) => e.toJson()).toList(),
  'rollback_of': ?instance.rollbackOf,
  'slug': instance.slug,
  'summary': instance.summary,
  'title': instance.title,
  'toc': instance.toc.map((e) => e.toJson()).toList(),
  'version_no': ?WikiVersionDetail._write_versionNo(instance.versionNo),
};
