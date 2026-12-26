// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'reading_status.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReadingStatus _$ReadingStatusFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'available_at',
      'confirmed',
      'confirmed_at',
      'digest',
      'min_read_seconds',
      'require_reread',
      'requires_reading',
      'reread_version',
      'slug',
      'started_at',
      'version',
    ],
    requiredKeys: const [
      'confirmed',
      'min_read_seconds',
      'require_reread',
      'requires_reading',
      'slug',
    ],
    disallowNullValues: const [
      'available_at',
      'confirmed',
      'confirmed_at',
      'digest',
      'min_read_seconds',
      'require_reread',
      'requires_reading',
      'reread_version',
      'slug',
      'started_at',
      'version',
    ],
  );
  return ReadingStatus(
    availableAt: ReadingStatus._read_availableAt(json['available_at']),
    confirmed: json['confirmed'] as bool,
    confirmedAt: ReadingStatus._read_confirmedAt(json['confirmed_at']),
    digest: json['digest'] as String?,
    minReadSeconds: ReadingStatus._read_minReadSeconds(
      json['min_read_seconds'],
    ),
    requireReread: json['require_reread'] as bool,
    requiresReading: json['requires_reading'] as bool,
    rereadVersion: json['reread_version'] as String?,
    slug: json['slug'] as String,
    startedAt: ReadingStatus._read_startedAt(json['started_at']),
    version: json['version'] as String?,
  );
}

Map<String, dynamic> _$ReadingStatusToJson(ReadingStatus instance) =>
    <String, dynamic>{
      'available_at': ?ReadingStatus._write_availableAt(instance.availableAt),
      'confirmed': instance.confirmed,
      'confirmed_at': ?ReadingStatus._write_confirmedAt(instance.confirmedAt),
      'digest': ?instance.digest,
      'min_read_seconds': ?ReadingStatus._write_minReadSeconds(
        instance.minReadSeconds,
      ),
      'require_reread': instance.requireReread,
      'requires_reading': instance.requiresReading,
      'reread_version': ?instance.rereadVersion,
      'slug': instance.slug,
      'started_at': ?ReadingStatus._write_startedAt(instance.startedAt),
      'version': ?instance.version,
    };
