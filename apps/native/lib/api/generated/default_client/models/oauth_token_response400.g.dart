// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_token_response400.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthTokenResponse400 _$OauthTokenResponse400FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthTokenResponse400(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthTokenResponse400._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthTokenResponse400._readExtras(
            OauthTokenResponse400._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthTokenResponse400ToJson(
  OauthTokenResponse400 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
