// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_introspect_response401.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthIntrospectResponse401 _$OauthIntrospectResponse401FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthIntrospectResponse401(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthIntrospectResponse401._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthIntrospectResponse401._readExtras(
            OauthIntrospectResponse401._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthIntrospectResponse401ToJson(
  OauthIntrospectResponse401 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
