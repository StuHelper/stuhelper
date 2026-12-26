// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'moderation_message_receipt.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ModerationMessageReceipt _$ModerationMessageReceiptFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['id'],
    requiredKeys: const ['id'],
    disallowNullValues: const ['id'],
  );
  return ModerationMessageReceipt(id: json['id'] as String);
}

Map<String, dynamic> _$ModerationMessageReceiptToJson(
  ModerationMessageReceipt instance,
) => <String, dynamic>{'id': instance.id};
