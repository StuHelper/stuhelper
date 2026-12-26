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
      'mime_type',
      'size_bytes',
      'url',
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
      'mime_type',
      'size_bytes',
      'url',
    ],
  );
  return WikiImage(
    assetId: json['asset_id'] as String,
    filename: json['filename'] as String,
    mimeType: json['mime_type'] as String,
    sizeBytes: WikiImage._read_sizeBytes(json['size_bytes']),
    url: json['url'] as String,
  );
}

Map<String, dynamic> _$WikiImageToJson(WikiImage instance) => <String, dynamic>{
  'asset_id': instance.assetId,
  'filename': instance.filename,
  'mime_type': instance.mimeType,
  'size_bytes': ?WikiImage._write_sizeBytes(instance.sizeBytes),
  'url': instance.url,
};
