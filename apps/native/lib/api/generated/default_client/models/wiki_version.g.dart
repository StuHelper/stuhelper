// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_version.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiVersion _$WikiVersionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'added_lines',
      'author',
      'checked',
      'id',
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
  return WikiVersion(
    addedLines: WikiVersion._read_addedLines(json['added_lines']),
    author: json['author'] == null
        ? null
        : WikiAuthor.fromJson(json['author'] as Map<String, dynamic>),
    checked: json['checked'] as bool,
    id: json['id'] as String,
    origin: json['origin'] as String,
    publishedAt: WikiVersion._read_publishedAt(json['published_at']),
    removedLines: WikiVersion._read_removedLines(json['removed_lines']),
    rollbackOf: json['rollback_of'] as String?,
    slug: json['slug'] as String,
    summary: json['summary'] as String,
    title: json['title'] as String,
    versionNo: WikiVersion._read_versionNo(json['version_no']),
  );
}

Map<String, dynamic> _$WikiVersionToJson(WikiVersion instance) =>
    <String, dynamic>{
      'added_lines': ?WikiVersion._write_addedLines(instance.addedLines),
      'author': instance.author?.toJson(),
      'checked': instance.checked,
      'id': instance.id,
      'origin': instance.origin,
      'published_at': ?WikiVersion._write_publishedAt(instance.publishedAt),
      'removed_lines': ?WikiVersion._write_removedLines(instance.removedLines),
      'rollback_of': ?instance.rollbackOf,
      'slug': instance.slug,
      'summary': instance.summary,
      'title': instance.title,
      'version_no': ?WikiVersion._write_versionNo(instance.versionNo),
    };
