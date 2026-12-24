// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_revoke_response401.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthRevokeResponse401 _$OauthRevokeResponse401FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthRevokeResponse401(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthRevokeResponse401._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthRevokeResponse401._readExtras(
            OauthRevokeResponse401._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthRevokeResponse401ToJson(
  OauthRevokeResponse401 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
