// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_version_text.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiVersionText _$WikiVersionTextFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'added_lines',
      'author',
      'checked',
      'id',
      'markdown',
      'origin',
      'published_at',
      'removed_lines',
      'rollback_of',
      'slug',
      'summary',
      'title',
      'version_no',
    ],
    requiredKeys: const [
      'author',
      'checked',
      'id',
      'markdown',
      'origin',
      'published_at',
      'slug',
      'summary',
      'title',
      'version_no',
    ],
    disallowNullValues: const [
      'added_lines',
      'checked',
      'id',
      'markdown',
      'origin',
      'published_at',
      'removed_lines',
      'rollback_of',
      'slug',
      'summary',
      'title',
      'version_no',
    ],
  );
  return WikiVersionText(
    addedLines: WikiVersionText._read_addedLines(json['added_lines']),
    author: json['author'] == null
        ? null
        : WikiAuthor.fromJson(json['author'] as Map<String, dynamic>),
    checked: json['checked'] as bool,
    id: json['id'] as String,
    markdown: json['markdown'] as String,
    origin: json['origin'] as String,
    publishedAt: WikiVersionText._read_publishedAt(json['published_at']),
    removedLines: WikiVersionText._read_removedLines(json['removed_lines']),
    rollbackOf: json['rollback_of'] as String?,
    slug: json['slug'] as String,
    summary: json['summary'] as String,
    title: json['title'] as String,
    versionNo: WikiVersionText._read_versionNo(json['version_no']),
  );
}

Map<String, dynamic> _$WikiVersionTextToJson(
  WikiVersionText instance,
) => <String, dynamic>{
  'added_lines': ?WikiVersionText._write_addedLines(instance.addedLines),
  'author': instance.author?.toJson(),
  'checked': instance.checked,
  'id': instance.id,
  'markdown': instance.markdown,
  'origin': instance.origin,
  'published_at': ?WikiVersionText._write_publishedAt(instance.publishedAt),
  'removed_lines': ?WikiVersionText._write_removedLines(instance.removedLines),
  'rollback_of': ?instance.rollbackOf,
  'slug': instance.slug,
  'summary': instance.summary,
  'title': instance.title,
  'version_no': ?WikiVersionText._write_versionNo(instance.versionNo),
};
