// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'feedback_attachment.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FeedbackAttachment _$FeedbackAttachmentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'created_at',
      'filename',
      'id',
      'message_id',
      'mime_type',
      'size_bytes',
      'status',
    ],
    requiredKeys: const [
      'created_at',
      'filename',
      'id',
      'message_id',
      'mime_type',
      'size_bytes',
      'status',
    ],
    disallowNullValues: const [
      'created_at',
      'filename',
      'id',
      'message_id',
      'mime_type',
      'size_bytes',
      'status',
    ],
  );
  return FeedbackAttachment(
    createdAt: FeedbackAttachment._read_createdAt(json['created_at']),
    filename: json['filename'] as String,
    id: json['id'] as String,
    messageId: json['message_id'] as String,
    mimeType: json['mime_type'] as String,
    sizeBytes: FeedbackAttachment._read_sizeBytes(json['size_bytes']),
    status: FeedbackAttachment._read_status(json['status']),
  );
}

Map<String, dynamic> _$FeedbackAttachmentToJson(FeedbackAttachment instance) =>
    <String, dynamic>{
      'created_at': ?FeedbackAttachment._write_createdAt(instance.createdAt),
      'filename': instance.filename,
      'id': instance.id,
      'message_id': instance.messageId,
      'mime_type': instance.mimeType,
      'size_bytes': ?FeedbackAttachment._write_sizeBytes(instance.sizeBytes),
      'status': ?FeedbackAttachment._write_status(instance.status),
    };
