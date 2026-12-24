// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_token_response503.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthTokenResponse503 _$OauthTokenResponse503FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthTokenResponse503(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthTokenResponse503._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthTokenResponse503._readExtras(
            OauthTokenResponse503._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthTokenResponse503ToJson(
  OauthTokenResponse503 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
