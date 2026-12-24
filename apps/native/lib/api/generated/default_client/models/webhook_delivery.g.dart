// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'webhook_delivery.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WebhookDelivery _$WebhookDeliveryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'app_id',
      'attempt_count',
      'created_at',
      'delivered_at',
      'error_code',
      'event_type',
      'http_status',
      'id',
      'status',
      'webhook_id',
    ],
    requiredKeys: const [
      'app_id',
      'attempt_count',
      'created_at',
      'error_code',
      'event_type',
      'http_status',
      'id',
      'status',
      'webhook_id',
    ],
    disallowNullValues: const [
      'app_id',
      'attempt_count',
      'created_at',
      'delivered_at',
      'error_code',
      'event_type',
      'http_status',
      'id',
      'status',
      'webhook_id',
    ],
  );
  return WebhookDelivery(
    appId: json['app_id'] as String,
    attemptCount: WebhookDelivery._read_attemptCount(json['attempt_count']),
    createdAt: WebhookDelivery._read_createdAt(json['created_at']),
    deliveredAt: WebhookDelivery._read_deliveredAt(json['delivered_at']),
    errorCode: json['error_code'] as String,
    eventType: json['event_type'] as String,
    httpStatus: WebhookDelivery._read_httpStatus(json['http_status']),
    id: json['id'] as String,
    status: WebhookDelivery._read_status(json['status']),
    webhookId: json['webhook_id'] as String,
  );
}

Map<String, dynamic> _$WebhookDeliveryToJson(
  WebhookDelivery instance,
) => <String, dynamic>{
  'app_id': instance.appId,
  'attempt_count': ?WebhookDelivery._write_attemptCount(instance.attemptCount),
  'created_at': ?WebhookDelivery._write_createdAt(instance.createdAt),
  'delivered_at': ?WebhookDelivery._write_deliveredAt(instance.deliveredAt),
  'error_code': instance.errorCode,
  'event_type': instance.eventType,
  'http_status': ?WebhookDelivery._write_httpStatus(instance.httpStatus),
  'id': instance.id,
  'status': ?WebhookDelivery._write_status(instance.status),
  'webhook_id': instance.webhookId,
};
