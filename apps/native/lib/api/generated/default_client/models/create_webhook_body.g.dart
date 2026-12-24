// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_webhook_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateWebhookBody _$CreateWebhookBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['description', 'events', 'url'],
    requiredKeys: const ['events', 'url'],
    disallowNullValues: const ['description', 'url'],
  );
  return CreateWebhookBody(
    description: json['description'] as String?,
    events: (json['events'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    url: json['url'] as String,
  );
}

Map<String, dynamic> _$CreateWebhookBodyToJson(CreateWebhookBody instance) =>
    <String, dynamic>{
      'description': ?instance.description,
      'events': instance.events,
      'url': instance.url,
    };
