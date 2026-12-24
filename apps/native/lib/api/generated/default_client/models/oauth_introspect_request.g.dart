// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_introspect_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthIntrospectRequest _$OauthIntrospectRequestFromJson(
  Map<String, dynamic> json,
) {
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
  return OauthIntrospectRequest(
    clientId: json['client_id'] as String?,
    clientSecret: json['client_secret'] as String?,
    token: json['token'] as String,
    tokenTypeHint: OauthIntrospectRequest._read_tokenTypeHint(
      json['token_type_hint'],
    ),
    additionalProperties:
        OauthIntrospectRequest._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthIntrospectRequest._readExtras(
            OauthIntrospectRequest._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthIntrospectRequestToJson(
  OauthIntrospectRequest instance,
) => <String, dynamic>{
  'client_id': ?instance.clientId,
  'client_secret': ?instance.clientSecret,
  'token': instance.token,
  'token_type_hint': ?OauthIntrospectRequest._write_tokenTypeHint(
    instance.tokenTypeHint,
  ),
};
