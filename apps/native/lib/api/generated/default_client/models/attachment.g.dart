// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'attachment.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Attachment _$AttachmentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'filename',
      'height',
      'mime_type',
      'preview_url',
      'size_bytes',
      'width',
    ],
    requiredKeys: const ['filename', 'mime_type', 'size_bytes'],
    disallowNullValues: const [
      'filename',
      'height',
      'mime_type',
      'preview_url',
      'size_bytes',
      'width',
    ],
  );
  return Attachment(
    filename: json['filename'] as String,
    height: Attachment._read_height(json['height']),
    mimeType: json['mime_type'] as String,
    previewUrl: json['preview_url'] as String?,
    sizeBytes: Attachment._read_sizeBytes(json['size_bytes']),
    width: Attachment._read_width(json['width']),
  );
}

Map<String, dynamic> _$AttachmentToJson(Attachment instance) =>
    <String, dynamic>{
      'filename': instance.filename,
      'height': ?Attachment._write_height(instance.height),
      'mime_type': instance.mimeType,
      'preview_url': ?instance.previewUrl,
      'size_bytes': ?Attachment._write_sizeBytes(instance.sizeBytes),
      'width': ?Attachment._write_width(instance.width),
    };
