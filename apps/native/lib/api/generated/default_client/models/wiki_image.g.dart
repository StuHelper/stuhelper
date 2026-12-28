// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_image.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiImage _$WikiImageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'asset_id',
      'filename',
      'height',
      'mime_type',
      'size_bytes',
      'url',
      'width',
    ],
    requiredKeys: const [
      'asset_id',
      'filename',
      'mime_type',
      'size_bytes',
      'url',
    ],
    disallowNullValues: const [
      'asset_id',
      'filename',
      'height',
      'mime_type',
      'size_bytes',
      'url',
      'width',
    ],
  );
  return WikiImage(
    assetId: json['asset_id'] as String,
    filename: json['filename'] as String,
    height: WikiImage._read_height(json['height']),
    mimeType: json['mime_type'] as String,
    sizeBytes: WikiImage._read_sizeBytes(json['size_bytes']),
    url: json['url'] as String,
    width: WikiImage._read_width(json['width']),
  );
}

Map<String, dynamic> _$WikiImageToJson(WikiImage instance) => <String, dynamic>{
  'asset_id': instance.assetId,
  'filename': instance.filename,
  'height': ?WikiImage._write_height(instance.height),
  'mime_type': instance.mimeType,
  'size_bytes': ?WikiImage._write_sizeBytes(instance.sizeBytes),
  'url': instance.url,
  'width': ?WikiImage._write_width(instance.width),
};
