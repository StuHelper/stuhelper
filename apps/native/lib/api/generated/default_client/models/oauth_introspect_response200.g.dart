// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_introspect_response200.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthIntrospectResponse200 _$OauthIntrospectResponse200FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['active'],
    disallowNullValues: const [
      'active',
      'aud',
      'client_id',
      'exp',
      'iat',
      'iss',
      'jti',
      'nbf',
      'scope',
      'sub',
      'token_type',
      'username',
    ],
  );
  return OauthIntrospectResponse200(
    active: json['active'] as bool,
    aud: (json['aud'] as List<dynamic>?)?.map((e) => e as String).toList(),
    clientId: json['client_id'] as String?,
    exp: OauthIntrospectResponse200._read_exp(json['exp']),
    iat: OauthIntrospectResponse200._read_iat(json['iat']),
    iss: json['iss'] as String?,
    jti: json['jti'] as String?,
    nbf: OauthIntrospectResponse200._read_nbf(json['nbf']),
    scope: json['scope'] as String?,
    sub: json['sub'] as String?,
    tokenType: json['token_type'] as String?,
    username: json['username'] as String?,
    additionalProperties:
        OauthIntrospectResponse200._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthIntrospectResponse200._readExtras(
            OauthIntrospectResponse200._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthIntrospectResponse200ToJson(
  OauthIntrospectResponse200 instance,
) => <String, dynamic>{
  'active': instance.active,
  'aud': ?instance.aud,
  'client_id': ?instance.clientId,
  'exp': ?OauthIntrospectResponse200._write_exp(instance.exp),
  'iat': ?OauthIntrospectResponse200._write_iat(instance.iat),
  'iss': ?instance.iss,
  'jti': ?instance.jti,
  'nbf': ?OauthIntrospectResponse200._write_nbf(instance.nbf),
  'scope': ?instance.scope,
  'sub': ?instance.sub,
  'token_type': ?instance.tokenType,
  'username': ?instance.username,
};
