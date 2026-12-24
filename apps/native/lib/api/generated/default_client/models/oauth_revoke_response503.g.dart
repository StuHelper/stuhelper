// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_revoke_response503.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthRevokeResponse503 _$OauthRevokeResponse503FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthRevokeResponse503(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthRevokeResponse503._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthRevokeResponse503._readExtras(
            OauthRevokeResponse503._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthRevokeResponse503ToJson(
  OauthRevokeResponse503 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
