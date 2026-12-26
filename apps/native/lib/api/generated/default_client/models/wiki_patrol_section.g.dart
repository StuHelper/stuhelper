// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_patrol_section.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiPatrolSection _$WikiPatrolSectionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['oldest_wait_seconds', 'pending_count', 'section_id'],
    requiredKeys: const ['oldest_wait_seconds', 'pending_count', 'section_id'],
    disallowNullValues: const [
      'oldest_wait_seconds',
      'pending_count',
      'section_id',
    ],
  );
  return WikiPatrolSection(
    oldestWaitSeconds: WikiPatrolSection._read_oldestWaitSeconds(
      json['oldest_wait_seconds'],
    ),
    pendingCount: WikiPatrolSection._read_pendingCount(json['pending_count']),
    sectionId: json['section_id'] as String,
  );
}

Map<String, dynamic> _$WikiPatrolSectionToJson(WikiPatrolSection instance) =>
    <String, dynamic>{
      'oldest_wait_seconds': ?WikiPatrolSection._write_oldestWaitSeconds(
        instance.oldestWaitSeconds,
      ),
      'pending_count': ?WikiPatrolSection._write_pendingCount(
        instance.pendingCount,
      ),
      'section_id': instance.sectionId,
    };
