// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_revoke_response403.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthRevokeResponse403 _$OauthRevokeResponse403FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthRevokeResponse403(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthRevokeResponse403._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthRevokeResponse403._readExtras(
            OauthRevokeResponse403._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthRevokeResponse403ToJson(
  OauthRevokeResponse403 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
