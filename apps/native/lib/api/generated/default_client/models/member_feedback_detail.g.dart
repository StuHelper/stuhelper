// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'member_feedback_detail.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MemberFeedbackDetail _$MemberFeedbackDetailFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'category',
      'closed_at',
      'created_at',
      'id',
      'messages',
      'received_at',
      'revision',
      'source',
      'state',
      'subject',
      'ticket_no',
      'updated_at',
    ],
    requiredKeys: const [
      'category',
      'created_at',
      'id',
      'messages',
      'received_at',
      'revision',
      'source',
      'state',
      'subject',
      'ticket_no',
      'updated_at',
    ],
    disallowNullValues: const [
      'category',
      'closed_at',
      'created_at',
      'id',
      'messages',
      'received_at',
      'revision',
      'source',
      'state',
      'subject',
      'ticket_no',
      'updated_at',
    ],
  );
  return MemberFeedbackDetail(
    category: MemberFeedbackDetail._read_category(json['category']),
    closedAt: MemberFeedbackDetail._read_closedAt(json['closed_at']),
    createdAt: MemberFeedbackDetail._read_createdAt(json['created_at']),
    id: json['id'] as String,
    messages: (json['messages'] as List<dynamic>)
        .map((e) => FeedbackMessage.fromJson(e as Map<String, dynamic>))
        .toList(),
    receivedAt: MemberFeedbackDetail._read_receivedAt(json['received_at']),
    revision: MemberFeedbackDetail._read_revision(json['revision']),
    source: MemberFeedbackDetail._read_source(json['source']),
    state: MemberFeedbackDetail._read_state(json['state']),
    subject: json['subject'] as String,
    ticketNo: json['ticket_no'] as String,
    updatedAt: MemberFeedbackDetail._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$MemberFeedbackDetailToJson(
  MemberFeedbackDetail instance,
) => <String, dynamic>{
  'category': ?MemberFeedbackDetail._write_category(instance.category),
  'closed_at': ?MemberFeedbackDetail._write_closedAt(instance.closedAt),
  'created_at': ?MemberFeedbackDetail._write_createdAt(instance.createdAt),
  'id': instance.id,
  'messages': instance.messages.map((e) => e.toJson()).toList(),
  'received_at': ?MemberFeedbackDetail._write_receivedAt(instance.receivedAt),
  'revision': ?MemberFeedbackDetail._write_revision(instance.revision),
  'source': ?MemberFeedbackDetail._write_source(instance.source),
  'state': ?MemberFeedbackDetail._write_state(instance.state),
  'subject': instance.subject,
  'ticket_no': instance.ticketNo,
  'updated_at': ?MemberFeedbackDetail._write_updatedAt(instance.updatedAt),
};
