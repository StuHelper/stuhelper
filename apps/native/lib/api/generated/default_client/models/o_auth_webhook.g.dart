// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'o_auth_webhook.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OAuthWebhook _$OAuthWebhookFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'app_id',
      'created_at',
      'description',
      'enabled',
      'events',
      'id',
      'revision',
      'secret_prefix',
      'signing_secret',
      'updated_at',
      'url',
    ],
    requiredKeys: const [
      'app_id',
      'created_at',
      'description',
      'enabled',
      'events',
      'id',
      'revision',
      'secret_prefix',
      'updated_at',
      'url',
    ],
    disallowNullValues: const [
      'app_id',
      'created_at',
      'description',
      'enabled',
      'events',
      'id',
      'revision',
      'secret_prefix',
      'signing_secret',
      'updated_at',
      'url',
    ],
  );
  return OAuthWebhook(
    appId: json['app_id'] as String,
    createdAt: OAuthWebhook._read_createdAt(json['created_at']),
    description: json['description'] as String,
    enabled: json['enabled'] as bool,
    events: (json['events'] as List<dynamic>).map((e) => e as String).toList(),
    id: json['id'] as String,
    revision: OAuthWebhook._read_revision(json['revision']),
    secretPrefix: json['secret_prefix'] as String,
    signingSecret: json['signing_secret'] as String?,
    updatedAt: OAuthWebhook._read_updatedAt(json['updated_at']),
    url: json['url'] as String,
  );
}

Map<String, dynamic> _$OAuthWebhookToJson(OAuthWebhook instance) =>
    <String, dynamic>{
      'app_id': instance.appId,
      'created_at': ?OAuthWebhook._write_createdAt(instance.createdAt),
      'description': instance.description,
      'enabled': instance.enabled,
      'events': instance.events,
      'id': instance.id,
      'revision': ?OAuthWebhook._write_revision(instance.revision),
      'secret_prefix': instance.secretPrefix,
      'signing_secret': ?instance.signingSecret,
      'updated_at': ?OAuthWebhook._write_updatedAt(instance.updatedAt),
      'url': instance.url,
    };
