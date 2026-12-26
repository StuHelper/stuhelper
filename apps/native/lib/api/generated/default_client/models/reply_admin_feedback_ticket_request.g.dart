// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'reply_admin_feedback_ticket_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReplyAdminFeedbackTicketRequest _$ReplyAdminFeedbackTicketRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['body', 'reason', 'reply_to_message_id'],
    requiredKeys: const ['body'],
    disallowNullValues: const ['body', 'reason', 'reply_to_message_id'],
  );
  return ReplyAdminFeedbackTicketRequest(
    body: json['body'] as String,
    reason: json['reason'] as String?,
    replyToMessageId: json['reply_to_message_id'] as String?,
  );
}

Map<String, dynamic> _$ReplyAdminFeedbackTicketRequestToJson(
  ReplyAdminFeedbackTicketRequest instance,
) => <String, dynamic>{
  'body': instance.body,
  'reason': ?instance.reason,
  'reply_to_message_id': ?instance.replyToMessageId,
};
