// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'webhook_delivery_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WebhookDeliveryPage _$WebhookDeliveryPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return WebhookDeliveryPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => WebhookDelivery.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$WebhookDeliveryPageToJson(
  WebhookDeliveryPage instance,
) => <String, dynamic>{
  'items': instance.items.map((e) => e.toJson()).toList(),
  'next_cursor': ?instance.nextCursor,
};
