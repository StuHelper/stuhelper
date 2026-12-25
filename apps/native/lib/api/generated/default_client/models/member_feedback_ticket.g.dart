// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'member_feedback_ticket.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MemberFeedbackTicket _$MemberFeedbackTicketFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'category',
      'closed_at',
      'created_at',
      'id',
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
      'received_at',
      'revision',
      'source',
      'state',
      'subject',
      'ticket_no',
      'updated_at',
    ],
  );
  return MemberFeedbackTicket(
    category: MemberFeedbackTicket._read_category(json['category']),
    closedAt: MemberFeedbackTicket._read_closedAt(json['closed_at']),
    createdAt: MemberFeedbackTicket._read_createdAt(json['created_at']),
    id: json['id'] as String,
    receivedAt: MemberFeedbackTicket._read_receivedAt(json['received_at']),
    revision: MemberFeedbackTicket._read_revision(json['revision']),
    source: MemberFeedbackTicket._read_source(json['source']),
    state: MemberFeedbackTicket._read_state(json['state']),
    subject: json['subject'] as String,
    ticketNo: json['ticket_no'] as String,
    updatedAt: MemberFeedbackTicket._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$MemberFeedbackTicketToJson(
  MemberFeedbackTicket instance,
) => <String, dynamic>{
  'category': ?MemberFeedbackTicket._write_category(instance.category),
  'closed_at': ?MemberFeedbackTicket._write_closedAt(instance.closedAt),
  'created_at': ?MemberFeedbackTicket._write_createdAt(instance.createdAt),
  'id': instance.id,
  'received_at': ?MemberFeedbackTicket._write_receivedAt(instance.receivedAt),
  'revision': ?MemberFeedbackTicket._write_revision(instance.revision),
  'source': ?MemberFeedbackTicket._write_source(instance.source),
  'state': ?MemberFeedbackTicket._write_state(instance.state),
  'subject': instance.subject,
  'ticket_no': instance.ticketNo,
  'updated_at': ?MemberFeedbackTicket._write_updatedAt(instance.updatedAt),
};
