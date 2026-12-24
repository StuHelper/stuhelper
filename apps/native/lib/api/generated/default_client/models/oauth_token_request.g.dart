// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_token_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthTokenRequest _$OauthTokenRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['grant_type'],
    disallowNullValues: const [
      'client_id',
      'client_secret',
      'code',
      'code_verifier',
      'grant_type',
      'redirect_uri',
      'refresh_token',
      'scope',
    ],
  );
  return OauthTokenRequest(
    clientId: json['client_id'] as String?,
    clientSecret: json['client_secret'] as String?,
    code: json['code'] as String?,
    codeVerifier: json['code_verifier'] as String?,
    grantType: OauthTokenRequest._read_grantType(json['grant_type']),
    redirectUri: json['redirect_uri'] as String?,
    refreshToken: json['refresh_token'] as String?,
    scope: json['scope'] as String?,
    additionalProperties:
        OauthTokenRequest._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthTokenRequest._readExtras(
            OauthTokenRequest._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthTokenRequestToJson(OauthTokenRequest instance) =>
    <String, dynamic>{
      'client_id': ?instance.clientId,
      'client_secret': ?instance.clientSecret,
      'code': ?instance.code,
      'code_verifier': ?instance.codeVerifier,
      'grant_type': ?OauthTokenRequest._write_grantType(instance.grantType),
      'redirect_uri': ?instance.redirectUri,
      'refresh_token': ?instance.refreshToken,
      'scope': ?instance.scope,
    };
