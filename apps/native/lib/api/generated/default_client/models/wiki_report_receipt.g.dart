// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_report_receipt.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiReportReceipt _$WikiReportReceiptFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id'],
    requiredKeys: const ['id'],
    disallowNullValues: const ['id'],
  );
  return WikiReportReceipt(id: json['id'] as String);
}

Map<String, dynamic> _$WikiReportReceiptToJson(WikiReportReceipt instance) =>
    <String, dynamic>{'id': instance.id};
