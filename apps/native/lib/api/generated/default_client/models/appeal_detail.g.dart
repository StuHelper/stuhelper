// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'appeal_detail.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AppealDetail _$AppealDetailFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'messages', 'state', 'subject', 'ticket_no'],
    requiredKeys: const ['id', 'messages', 'state', 'subject', 'ticket_no'],
    disallowNullValues: const [
      'id',
      'messages',
      'state',
      'subject',
      'ticket_no',
    ],
  );
  return AppealDetail(
    id: json['id'] as String,
    messages: (json['messages'] as List<dynamic>)
        .map((e) => AppealMessage.fromJson(e as Map<String, dynamic>))
        .toList(),
    state: json['state'] as String,
    subject: json['subject'] as String,
    ticketNo: json['ticket_no'] as String,
  );
}

Map<String, dynamic> _$AppealDetailToJson(AppealDetail instance) =>
    <String, dynamic>{
      'id': instance.id,
      'messages': instance.messages.map((e) => e.toJson()).toList(),
      'state': instance.state,
      'subject': instance.subject,
      'ticket_no': instance.ticketNo,
    };
