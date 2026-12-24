// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_o_auth_app_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateOAuthAppBody _$CreateOAuthAppBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'allowed_scopes',
      'client_type',
      'description',
      'grant_types',
      'homepage_url',
      'name',
      'redirect_uris',
    ],
    requiredKeys: const ['allowed_scopes', 'client_type', 'name'],
    disallowNullValues: const [
      'client_type',
      'description',
      'grant_types',
      'homepage_url',
      'name',
    ],
  );
  return CreateOAuthAppBody(
    allowedScopes: (json['allowed_scopes'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    clientType: CreateOAuthAppBody._read_clientType(json['client_type']),
    description: json['description'] as String?,
    grantTypes: (json['grant_types'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    homepageUrl: json['homepage_url'] as String?,
    name: json['name'] as String,
    redirectUris: (json['redirect_uris'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
  );
}

Map<String, dynamic> _$CreateOAuthAppBodyToJson(CreateOAuthAppBody instance) =>
    <String, dynamic>{
      'allowed_scopes': instance.allowedScopes,
      'client_type': ?CreateOAuthAppBody._write_clientType(instance.clientType),
      'description': ?instance.description,
      'grant_types': ?instance.grantTypes,
      'homepage_url': ?instance.homepageUrl,
      'name': instance.name,
      'redirect_uris': ?instance.redirectUris,
    };
