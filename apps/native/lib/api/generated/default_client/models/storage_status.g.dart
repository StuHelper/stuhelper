// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'storage_status.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

StorageStatus _$StorageStatusFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'active_key_id',
      'blobs',
      'bytes',
      'driver',
      'encryption_enabled',
      'healthy',
      'managed_replicas_corrupt',
      'managed_replicas_draining',
      'managed_replicas_healthy',
      'pending_rewrap_blobs',
      'restricted_blobs',
      'under_replicated_blobs',
    ],
    requiredKeys: const [
      'blobs',
      'bytes',
      'driver',
      'encryption_enabled',
      'healthy',
      'managed_replicas_corrupt',
      'managed_replicas_draining',
      'managed_replicas_healthy',
      'pending_rewrap_blobs',
      'restricted_blobs',
      'under_replicated_blobs',
    ],
    disallowNullValues: const [
      'active_key_id',
      'blobs',
      'bytes',
      'driver',
      'encryption_enabled',
      'healthy',
      'managed_replicas_corrupt',
      'managed_replicas_draining',
      'managed_replicas_healthy',
      'pending_rewrap_blobs',
      'restricted_blobs',
      'under_replicated_blobs',
    ],
  );
  return StorageStatus(
    activeKeyId: json['active_key_id'] as String?,
    blobs: StorageStatus._read_blobs(json['blobs']),
    bytes: StorageStatus._read_bytes(json['bytes']),
    driver: json['driver'] as String,
    encryptionEnabled: json['encryption_enabled'] as bool,
    healthy: json['healthy'] as bool,
    managedReplicasCorrupt: StorageStatus._read_managedReplicasCorrupt(
      json['managed_replicas_corrupt'],
    ),
    managedReplicasDraining: StorageStatus._read_managedReplicasDraining(
      json['managed_replicas_draining'],
    ),
    managedReplicasHealthy: StorageStatus._read_managedReplicasHealthy(
      json['managed_replicas_healthy'],
    ),
    pendingRewrapBlobs: StorageStatus._read_pendingRewrapBlobs(
      json['pending_rewrap_blobs'],
    ),
    restrictedBlobs: StorageStatus._read_restrictedBlobs(
      json['restricted_blobs'],
    ),
    underReplicatedBlobs: StorageStatus._read_underReplicatedBlobs(
      json['under_replicated_blobs'],
    ),
  );
}

Map<String, dynamic> _$StorageStatusToJson(
  StorageStatus instance,
) => <String, dynamic>{
  'active_key_id': ?instance.activeKeyId,
  'blobs': ?StorageStatus._write_blobs(instance.blobs),
  'bytes': ?StorageStatus._write_bytes(instance.bytes),
  'driver': instance.driver,
  'encryption_enabled': instance.encryptionEnabled,
  'healthy': instance.healthy,
  'managed_replicas_corrupt': ?StorageStatus._write_managedReplicasCorrupt(
    instance.managedReplicasCorrupt,
  ),
  'managed_replicas_draining': ?StorageStatus._write_managedReplicasDraining(
    instance.managedReplicasDraining,
  ),
  'managed_replicas_healthy': ?StorageStatus._write_managedReplicasHealthy(
    instance.managedReplicasHealthy,
  ),
  'pending_rewrap_blobs': ?StorageStatus._write_pendingRewrapBlobs(
    instance.pendingRewrapBlobs,
  ),
  'restricted_blobs': ?StorageStatus._write_restrictedBlobs(
    instance.restrictedBlobs,
  ),
  'under_replicated_blobs': ?StorageStatus._write_underReplicatedBlobs(
    instance.underReplicatedBlobs,
  ),
};
