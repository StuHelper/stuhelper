// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_token_response401.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthTokenResponse401 _$OauthTokenResponse401FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthTokenResponse401(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthTokenResponse401._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthTokenResponse401._readExtras(
            OauthTokenResponse401._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthTokenResponse401ToJson(
  OauthTokenResponse401 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
