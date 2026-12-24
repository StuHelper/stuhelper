// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_webhook_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateWebhookBody _$UpdateWebhookBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'description',
      'enabled',
      'events',
      'expected_revision',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'description',
      'enabled',
      'events',
      'expected_revision',
    ],
  );
  return UpdateWebhookBody(
    description: json['description'] as String?,
    enabled: json['enabled'] as bool?,
    events: (json['events'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    expectedRevision: UpdateWebhookBody._read_expectedRevision(
      json['expected_revision'],
    ),
  );
}

Map<String, dynamic> _$UpdateWebhookBodyToJson(UpdateWebhookBody instance) =>
    <String, dynamic>{
      'description': ?instance.description,
      'enabled': ?instance.enabled,
      'events': ?instance.events,
      'expected_revision': ?UpdateWebhookBody._write_expectedRevision(
        instance.expectedRevision,
      ),
    };
