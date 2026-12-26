// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'append_moderation_appeal_message_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AppendModerationAppealMessageRequest
_$AppendModerationAppealMessageRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['body'],
    requiredKeys: const ['body'],
    disallowNullValues: const ['body'],
  );
  return AppendModerationAppealMessageRequest(body: json['body'] as String);
}

Map<String, dynamic> _$AppendModerationAppealMessageRequestToJson(
  AppendModerationAppealMessageRequest instance,
) => <String, dynamic>{'body': instance.body};
