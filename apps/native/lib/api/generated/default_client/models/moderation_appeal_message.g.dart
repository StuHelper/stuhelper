// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'moderation_appeal_message.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ModerationAppealMessage _$ModerationAppealMessageFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['body', 'created_at', 'id'],
    requiredKeys: const ['body', 'created_at', 'id'],
    disallowNullValues: const ['body', 'created_at', 'id'],
  );
  return ModerationAppealMessage(
    body: json['body'] as String,
    createdAt: ModerationAppealMessage._read_createdAt(json['created_at']),
    id: json['id'] as String,
  );
}

Map<String, dynamic> _$ModerationAppealMessageToJson(
  ModerationAppealMessage instance,
) => <String, dynamic>{
  'body': instance.body,
  'created_at': ?ModerationAppealMessage._write_createdAt(instance.createdAt),
  'id': instance.id,
};
