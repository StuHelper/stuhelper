// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'appeal_message.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AppealMessage _$AppealMessageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['body', 'created_at', 'direction'],
    requiredKeys: const ['body', 'created_at', 'direction'],
    disallowNullValues: const ['body', 'created_at', 'direction'],
  );
  return AppealMessage(
    body: json['body'] as String,
    createdAt: AppealMessage._read_createdAt(json['created_at']),
    direction: json['direction'] as String,
  );
}

Map<String, dynamic> _$AppealMessageToJson(AppealMessage instance) =>
    <String, dynamic>{
      'body': instance.body,
      'created_at': ?AppealMessage._write_createdAt(instance.createdAt),
      'direction': instance.direction,
    };
