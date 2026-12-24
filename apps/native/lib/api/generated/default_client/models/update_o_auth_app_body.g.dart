// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_o_auth_app_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateOAuthAppBody _$UpdateOAuthAppBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'allowed_scopes',
      'description',
      'expected_revision',
      'grant_types',
      'homepage_url',
      'name',
      'redirect_uris',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'allowed_scopes',
      'description',
      'expected_revision',
      'grant_types',
      'homepage_url',
      'name',
      'redirect_uris',
    ],
  );
  return UpdateOAuthAppBody(
    allowedScopes: (json['allowed_scopes'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    description: json['description'] as String?,
    expectedRevision: UpdateOAuthAppBody._read_expectedRevision(
      json['expected_revision'],
    ),
    grantTypes: (json['grant_types'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    homepageUrl: json['homepage_url'] as String?,
    name: json['name'] as String?,
    redirectUris: (json['redirect_uris'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
  );
}

Map<String, dynamic> _$UpdateOAuthAppBodyToJson(UpdateOAuthAppBody instance) =>
    <String, dynamic>{
      'allowed_scopes': ?instance.allowedScopes,
      'description': ?instance.description,
      'expected_revision': ?UpdateOAuthAppBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'grant_types': ?instance.grantTypes,
      'homepage_url': ?instance.homepageUrl,
      'name': ?instance.name,
      'redirect_uris': ?instance.redirectUris,
    };
