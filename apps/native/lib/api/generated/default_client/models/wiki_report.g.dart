// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_report.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiReport _$WikiReportFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'category',
      'created_at',
      'decision_action',
      'id',
      'revision_id',
      'short_code',
      'state',
      'ticket_no',
      'title',
    ],
    requiredKeys: const [
      'category',
      'created_at',
      'decision_action',
      'id',
      'state',
      'ticket_no',
    ],
    disallowNullValues: const [
      'category',
      'created_at',
      'decision_action',
      'id',
      'revision_id',
      'short_code',
      'state',
      'ticket_no',
      'title',
    ],
  );
  return WikiReport(
    category: json['category'] as String,
    createdAt: WikiReport._read_createdAt(json['created_at']),
    decisionAction: json['decision_action'] as String,
    id: json['id'] as String,
    revisionId: json['revision_id'] as String?,
    shortCode: json['short_code'] as String?,
    state: json['state'] as String,
    ticketNo: json['ticket_no'] as String,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$WikiReportToJson(WikiReport instance) =>
    <String, dynamic>{
      'category': instance.category,
      'created_at': ?WikiReport._write_createdAt(instance.createdAt),
      'decision_action': instance.decisionAction,
      'id': instance.id,
      'revision_id': ?instance.revisionId,
      'short_code': ?instance.shortCode,
      'state': instance.state,
      'ticket_no': instance.ticketNo,
      'title': ?instance.title,
    };
