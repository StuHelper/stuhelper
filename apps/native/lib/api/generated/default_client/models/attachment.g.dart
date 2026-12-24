// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'attachment.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Attachment _$AttachmentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['filename', 'mime_type', 'preview_url', 'size_bytes'],
    requiredKeys: const ['filename', 'mime_type', 'size_bytes'],
    disallowNullValues: const [
      'filename',
      'mime_type',
      'preview_url',
      'size_bytes',
    ],
  );
  return Attachment(
    filename: json['filename'] as String,
    mimeType: json['mime_type'] as String,
    previewUrl: json['preview_url'] as String?,
    sizeBytes: Attachment._read_sizeBytes(json['size_bytes']),
  );
}

Map<String, dynamic> _$AttachmentToJson(Attachment instance) =>
    <String, dynamic>{
      'filename': instance.filename,
      'mime_type': instance.mimeType,
      'preview_url': ?instance.previewUrl,
      'size_bytes': ?Attachment._write_sizeBytes(instance.sizeBytes),
    };
