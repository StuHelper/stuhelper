// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'appeal_receipt.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AppealReceipt _$AppealReceiptFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'ticket_no'],
    requiredKeys: const ['id', 'ticket_no'],
    disallowNullValues: const ['id', 'ticket_no'],
  );
  return AppealReceipt(
    id: json['id'] as String,
    ticketNo: json['ticket_no'] as String,
  );
}

Map<String, dynamic> _$AppealReceiptToJson(AppealReceipt instance) =>
    <String, dynamic>{'id': instance.id, 'ticket_no': instance.ticketNo};
