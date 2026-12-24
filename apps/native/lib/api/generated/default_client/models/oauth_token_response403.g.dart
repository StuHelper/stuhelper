// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_token_response403.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthTokenResponse403 _$OauthTokenResponse403FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthTokenResponse403(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthTokenResponse403._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthTokenResponse403._readExtras(
            OauthTokenResponse403._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthTokenResponse403ToJson(
  OauthTokenResponse403 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
