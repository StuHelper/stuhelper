// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'authorize_preview.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AuthorizePreview _$AuthorizePreviewFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'already_granted_scopes',
      'app_id',
      'client_id',
      'description',
      'homepage_url',
      'name',
      'redirect_uri',
      'requested_scopes',
      'state',
    ],
    requiredKeys: const [
      'already_granted_scopes',
      'app_id',
      'client_id',
      'description',
      'homepage_url',
      'name',
      'redirect_uri',
      'requested_scopes',
      'state',
    ],
    disallowNullValues: const [
      'already_granted_scopes',
      'app_id',
      'client_id',
      'description',
      'homepage_url',
      'name',
      'redirect_uri',
      'requested_scopes',
      'state',
    ],
  );
  return AuthorizePreview(
    alreadyGrantedScopes: (json['already_granted_scopes'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    appId: json['app_id'] as String,
    clientId: json['client_id'] as String,
    description: json['description'] as String,
    homepageUrl: json['homepage_url'] as String,
    name: json['name'] as String,
    redirectUri: json['redirect_uri'] as String,
    requestedScopes: (json['requested_scopes'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    state: json['state'] as String,
  );
}

Map<String, dynamic> _$AuthorizePreviewToJson(AuthorizePreview instance) =>
    <String, dynamic>{
      'already_granted_scopes': instance.alreadyGrantedScopes,
      'app_id': instance.appId,
      'client_id': instance.clientId,
      'description': instance.description,
      'homepage_url': instance.homepageUrl,
      'name': instance.name,
      'redirect_uri': instance.redirectUri,
      'requested_scopes': instance.requestedScopes,
      'state': instance.state,
    };
