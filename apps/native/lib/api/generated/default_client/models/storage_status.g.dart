// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'storage_status.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

StorageStatus _$StorageStatusFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['blobs', 'bytes', 'driver', 'healthy'],
    requiredKeys: const ['blobs', 'bytes', 'driver', 'healthy'],
    disallowNullValues: const ['blobs', 'bytes', 'driver', 'healthy'],
  );
  return StorageStatus(
    blobs: StorageStatus._read_blobs(json['blobs']),
    bytes: StorageStatus._read_bytes(json['bytes']),
    driver: json['driver'] as String,
    healthy: json['healthy'] as bool,
  );
}

Map<String, dynamic> _$StorageStatusToJson(StorageStatus instance) =>
    <String, dynamic>{
      'blobs': ?StorageStatus._write_blobs(instance.blobs),
      'bytes': ?StorageStatus._write_bytes(instance.bytes),
      'driver': instance.driver,
      'healthy': instance.healthy,
    };
