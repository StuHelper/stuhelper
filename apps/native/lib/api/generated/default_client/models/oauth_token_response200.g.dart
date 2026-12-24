// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_token_response200.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthTokenResponse200 _$OauthTokenResponse200FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['access_token', 'token_type'],
    disallowNullValues: const [
      'access_token',
      'expires_in',
      'refresh_token',
      'scope',
      'token_type',
    ],
  );
  return OauthTokenResponse200(
    accessToken: json['access_token'] as String,
    expiresIn: OauthTokenResponse200._read_expiresIn(json['expires_in']),
    refreshToken: json['refresh_token'] as String?,
    scope: json['scope'] as String?,
    tokenType: json['token_type'] as String,
    additionalProperties:
        OauthTokenResponse200._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthTokenResponse200._readExtras(
            OauthTokenResponse200._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthTokenResponse200ToJson(
  OauthTokenResponse200 instance,
) => <String, dynamic>{
  'access_token': instance.accessToken,
  'expires_in': ?OauthTokenResponse200._write_expiresIn(instance.expiresIn),
  'refresh_token': ?instance.refreshToken,
  'scope': ?instance.scope,
  'token_type': instance.tokenType,
};
