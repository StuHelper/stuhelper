// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'resource_file.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ResourceFile _$ResourceFileFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'display_name',
      'id',
      'media_asset_id',
      'mime_type',
      'sha256',
      'size_bytes',
    ],
    requiredKeys: const [
      'display_name',
      'id',
      'mime_type',
      'sha256',
      'size_bytes',
    ],
    disallowNullValues: const [
      'display_name',
      'id',
      'media_asset_id',
      'mime_type',
      'sha256',
      'size_bytes',
    ],
  );
  return ResourceFile(
    displayName: json['display_name'] as String,
    id: json['id'] as String,
    mediaAssetId: json['media_asset_id'] as String?,
    mimeType: json['mime_type'] as String,
    sha256: json['sha256'] as String,
    sizeBytes: ResourceFile._read_sizeBytes(json['size_bytes']),
  );
}

Map<String, dynamic> _$ResourceFileToJson(ResourceFile instance) =>
    <String, dynamic>{
      'display_name': instance.displayName,
      'id': instance.id,
      'media_asset_id': ?instance.mediaAssetId,
      'mime_type': instance.mimeType,
      'sha256': instance.sha256,
      'size_bytes': ?ResourceFile._write_sizeBytes(instance.sizeBytes),
    };
