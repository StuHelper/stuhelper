// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_history_entry.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiHistoryEntry _$WikiHistoryEntryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'checked_at',
      'checked_from_revision_id',
      'id',
      'origin',
      'published_at',
      'suppressed',
      'title',
      'version_no',
    ],
    requiredKeys: const [
      'id',
      'origin',
      'published_at',
      'suppressed',
      'title',
      'version_no',
    ],
    disallowNullValues: const [
      'checked_at',
      'checked_from_revision_id',
      'id',
      'origin',
      'published_at',
      'suppressed',
      'title',
      'version_no',
    ],
  );
  return WikiHistoryEntry(
    checkedAt: WikiHistoryEntry._read_checkedAt(json['checked_at']),
    checkedFromRevisionId: json['checked_from_revision_id'] as String?,
    id: json['id'] as String,
    origin: json['origin'] as String,
    publishedAt: WikiHistoryEntry._read_publishedAt(json['published_at']),
    suppressed: json['suppressed'] as bool,
    title: json['title'] as String,
    versionNo: WikiHistoryEntry._read_versionNo(json['version_no']),
  );
}

Map<String, dynamic> _$WikiHistoryEntryToJson(
  WikiHistoryEntry instance,
) => <String, dynamic>{
  'checked_at': ?WikiHistoryEntry._write_checkedAt(instance.checkedAt),
  'checked_from_revision_id': ?instance.checkedFromRevisionId,
  'id': instance.id,
  'origin': instance.origin,
  'published_at': ?WikiHistoryEntry._write_publishedAt(instance.publishedAt),
  'suppressed': instance.suppressed,
  'title': instance.title,
  'version_no': ?WikiHistoryEntry._write_versionNo(instance.versionNo),
};
