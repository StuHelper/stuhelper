// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'upload.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Upload _$UploadFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'asset_id',
      'declared_size',
      'detected_mime',
      'filename',
      'id',
      'sha256',
      'state',
      'uploaded_bytes',
    ],
    requiredKeys: const [
      'declared_size',
      'filename',
      'id',
      'state',
      'uploaded_bytes',
    ],
    disallowNullValues: const [
      'asset_id',
      'declared_size',
      'detected_mime',
      'filename',
      'id',
      'sha256',
      'state',
      'uploaded_bytes',
    ],
  );
  return Upload(
    assetId: json['asset_id'] as String?,
    declaredSize: Upload._read_declaredSize(json['declared_size']),
    detectedMime: json['detected_mime'] as String?,
    filename: json['filename'] as String,
    id: json['id'] as String,
    sha256: json['sha256'] as String?,
    state: json['state'] as String,
    uploadedBytes: Upload._read_uploadedBytes(json['uploaded_bytes']),
  );
}

Map<String, dynamic> _$UploadToJson(Upload instance) => <String, dynamic>{
  'asset_id': ?instance.assetId,
  'declared_size': ?Upload._write_declaredSize(instance.declaredSize),
  'detected_mime': ?instance.detectedMime,
  'filename': instance.filename,
  'id': instance.id,
  'sha256': ?instance.sha256,
  'state': instance.state,
  'uploaded_bytes': ?Upload._write_uploadedBytes(instance.uploadedBytes),
};
