// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_preview_image.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiPreviewImage _$WikiPreviewImageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'asset_id',
      'filename',
      'height',
      'mime_type',
      'size_bytes',
      'width',
    ],
    requiredKeys: const ['asset_id', 'filename', 'mime_type', 'size_bytes'],
    disallowNullValues: const [
      'asset_id',
      'filename',
      'height',
      'mime_type',
      'size_bytes',
      'width',
    ],
  );
  return WikiPreviewImage(
    assetId: json['asset_id'] as String,
    filename: json['filename'] as String,
    height: WikiPreviewImage._read_height(json['height']),
    mimeType: json['mime_type'] as String,
    sizeBytes: WikiPreviewImage._read_sizeBytes(json['size_bytes']),
    width: WikiPreviewImage._read_width(json['width']),
  );
}

Map<String, dynamic> _$WikiPreviewImageToJson(WikiPreviewImage instance) =>
    <String, dynamic>{
      'asset_id': instance.assetId,
      'filename': instance.filename,
      'height': ?WikiPreviewImage._write_height(instance.height),
      'mime_type': instance.mimeType,
      'size_bytes': ?WikiPreviewImage._write_sizeBytes(instance.sizeBytes),
      'width': ?WikiPreviewImage._write_width(instance.width),
    };
