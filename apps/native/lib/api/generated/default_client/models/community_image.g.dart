// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'community_image.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommunityImage _$CommunityImageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['media_asset_id', 'mime_type', 'size_bytes'],
    requiredKeys: const ['media_asset_id', 'mime_type', 'size_bytes'],
    disallowNullValues: const ['media_asset_id', 'mime_type', 'size_bytes'],
  );
  return CommunityImage(
    mediaAssetId: json['media_asset_id'] as String,
    mimeType: json['mime_type'] as String,
    sizeBytes: CommunityImage._read_sizeBytes(json['size_bytes']),
  );
}

Map<String, dynamic> _$CommunityImageToJson(CommunityImage instance) =>
    <String, dynamic>{
      'media_asset_id': instance.mediaAssetId,
      'mime_type': instance.mimeType,
      'size_bytes': ?CommunityImage._write_sizeBytes(instance.sizeBytes),
    };
