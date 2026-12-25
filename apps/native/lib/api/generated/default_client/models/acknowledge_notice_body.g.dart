// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'acknowledge_notice_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AcknowledgeNoticeBody _$AcknowledgeNoticeBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['ack_note', 'acknowledgement'],
    requiredKeys: const ['acknowledgement'],
    disallowNullValues: const ['ack_note', 'acknowledgement'],
  );
  return AcknowledgeNoticeBody(
    ackNote: json['ack_note'] as String?,
    acknowledgement: AcknowledgeNoticeBody._read_acknowledgement(
      json['acknowledgement'],
    ),
  );
}

Map<String, dynamic> _$AcknowledgeNoticeBodyToJson(
  AcknowledgeNoticeBody instance,
) => <String, dynamic>{
  'ack_note': ?instance.ackNote,
  'acknowledgement': ?AcknowledgeNoticeBody._write_acknowledgement(
    instance.acknowledgement,
  ),
};
