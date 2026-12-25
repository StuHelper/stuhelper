// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'o_auth_app.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OAuthApp _$OAuthAppFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'allowed_scopes',
      'client_id',
      'client_secret',
      'client_type',
      'created_at',
      'daily_quota',
      'decision_reason',
      'description',
      'grant_types',
      'homepage_url',
      'id',
      'name',
      'owner_id',
      'owner_username',
      'redirect_uris',
      'revision',
      'secret_prefix',
      'state',
      'updated_at',
    ],
    requiredKeys: const [
      'allowed_scopes',
      'client_id',
      'client_type',
      'created_at',
      'daily_quota',
      'decision_reason',
      'description',
      'grant_types',
      'homepage_url',
      'id',
      'name',
      'owner_id',
      'redirect_uris',
      'revision',
      'secret_prefix',
      'state',
      'updated_at',
    ],
    disallowNullValues: const [
      'allowed_scopes',
      'client_id',
      'client_secret',
      'client_type',
      'created_at',
      'daily_quota',
      'decision_reason',
      'description',
      'grant_types',
      'homepage_url',
      'id',
      'name',
      'owner_id',
      'owner_username',
      'redirect_uris',
      'revision',
      'secret_prefix',
      'state',
      'updated_at',
    ],
  );
  return OAuthApp(
    allowedScopes: (json['allowed_scopes'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    clientId: json['client_id'] as String,
    clientSecret: json['client_secret'] as String?,
    clientType: OAuthApp._read_clientType(json['client_type']),
    createdAt: OAuthApp._read_createdAt(json['created_at']),
    dailyQuota: OAuthApp._read_dailyQuota(json['daily_quota']),
    decisionReason: json['decision_reason'] as String,
    description: json['description'] as String,
    grantTypes: (json['grant_types'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    homepageUrl: json['homepage_url'] as String,
    id: json['id'] as String,
    name: json['name'] as String,
    ownerId: json['owner_id'] as String,
    ownerUsername: json['owner_username'] as String?,
    redirectUris: (json['redirect_uris'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    revision: OAuthApp._read_revision(json['revision']),
    secretPrefix: json['secret_prefix'] as String,
    state: OAuthApp._read_state(json['state']),
    updatedAt: OAuthApp._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$OAuthAppToJson(OAuthApp instance) => <String, dynamic>{
  'allowed_scopes': instance.allowedScopes,
  'client_id': instance.clientId,
  'client_secret': ?instance.clientSecret,
  'client_type': ?OAuthApp._write_clientType(instance.clientType),
  'created_at': ?OAuthApp._write_createdAt(instance.createdAt),
  'daily_quota': ?OAuthApp._write_dailyQuota(instance.dailyQuota),
  'decision_reason': instance.decisionReason,
  'description': instance.description,
  'grant_types': instance.grantTypes,
  'homepage_url': instance.homepageUrl,
  'id': instance.id,
  'name': instance.name,
  'owner_id': instance.ownerId,
  'owner_username': ?instance.ownerUsername,
  'redirect_uris': instance.redirectUris,
  'revision': ?OAuthApp._write_revision(instance.revision),
  'secret_prefix': instance.secretPrefix,
  'state': ?OAuthApp._write_state(instance.state),
  'updated_at': ?OAuthApp._write_updatedAt(instance.updatedAt),
};
