// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'feedback_message.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FeedbackMessage _$FeedbackMessageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'attachments',
      'author_name',
      'body',
      'created_at',
      'delivery_state',
      'direction',
      'id',
    ],
    requiredKeys: const [
      'attachments',
      'author_name',
      'body',
      'created_at',
      'delivery_state',
      'direction',
      'id',
    ],
    disallowNullValues: const [
      'attachments',
      'author_name',
      'body',
      'created_at',
      'delivery_state',
      'direction',
      'id',
    ],
  );
  return FeedbackMessage(
    attachments: (json['attachments'] as List<dynamic>)
        .map((e) => FeedbackAttachment.fromJson(e as Map<String, dynamic>))
        .toList(),
    authorName: json['author_name'] as String,
    body: json['body'] as String,
    createdAt: FeedbackMessage._read_createdAt(json['created_at']),
    deliveryState: FeedbackMessage._read_deliveryState(json['delivery_state']),
    direction: FeedbackMessage._read_direction(json['direction']),
    id: json['id'] as String,
  );
}

Map<String, dynamic> _$FeedbackMessageToJson(FeedbackMessage instance) =>
    <String, dynamic>{
      'attachments': instance.attachments.map((e) => e.toJson()).toList(),
      'author_name': instance.authorName,
      'body': instance.body,
      'created_at': ?FeedbackMessage._write_createdAt(instance.createdAt),
      'delivery_state': ?FeedbackMessage._write_deliveryState(
        instance.deliveryState,
      ),
      'direction': ?FeedbackMessage._write_direction(instance.direction),
      'id': instance.id,
    };
