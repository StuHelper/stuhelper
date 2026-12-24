// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_revoke_response400.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthRevokeResponse400 _$OauthRevokeResponse400FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthRevokeResponse400(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthRevokeResponse400._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthRevokeResponse400._readExtras(
            OauthRevokeResponse400._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthRevokeResponse400ToJson(
  OauthRevokeResponse400 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
