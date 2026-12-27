// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_revision.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiRevision _$WikiRevisionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'added_lines',
      'id',
      'origin',
      'published_at',
      'removed_lines',
      'slug',
      'summary',
      'title',
      'version_no',
    ],
    requiredKeys: const [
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
      'id',
      'origin',
      'published_at',
      'removed_lines',
      'slug',
      'summary',
      'title',
      'version_no',
    ],
  );
  return WikiRevision(
    addedLines: WikiRevision._read_addedLines(json['added_lines']),
    id: json['id'] as String,
    origin: json['origin'] as String,
    publishedAt: WikiRevision._read_publishedAt(json['published_at']),
    removedLines: WikiRevision._read_removedLines(json['removed_lines']),
    slug: json['slug'] as String,
    summary: json['summary'] as String,
    title: json['title'] as String,
    versionNo: WikiRevision._read_versionNo(json['version_no']),
  );
}

Map<String, dynamic> _$WikiRevisionToJson(WikiRevision instance) =>
    <String, dynamic>{
      'added_lines': ?WikiRevision._write_addedLines(instance.addedLines),
      'id': instance.id,
      'origin': instance.origin,
      'published_at': ?WikiRevision._write_publishedAt(instance.publishedAt),
      'removed_lines': ?WikiRevision._write_removedLines(instance.removedLines),
      'slug': instance.slug,
      'summary': instance.summary,
      'title': instance.title,
      'version_no': ?WikiRevision._write_versionNo(instance.versionNo),
    };
