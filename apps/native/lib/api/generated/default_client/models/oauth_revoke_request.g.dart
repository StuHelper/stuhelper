// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_revoke_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthRevokeRequest _$OauthRevokeRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['token'],
    disallowNullValues: const [
      'client_id',
      'client_secret',
      'token',
      'token_type_hint',
    ],
  );
  return OauthRevokeRequest(
    clientId: json['client_id'] as String?,
    clientSecret: json['client_secret'] as String?,
    token: json['token'] as String,
    tokenTypeHint: OauthRevokeRequest._read_tokenTypeHint(
      json['token_type_hint'],
    ),
    additionalProperties:
        OauthRevokeRequest._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthRevokeRequest._readExtras(
            OauthRevokeRequest._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthRevokeRequestToJson(OauthRevokeRequest instance) =>
    <String, dynamic>{
      'client_id': ?instance.clientId,
      'client_secret': ?instance.clientSecret,
      'token': instance.token,
      'token_type_hint': ?OauthRevokeRequest._write_tokenTypeHint(
        instance.tokenTypeHint,
      ),
    };
