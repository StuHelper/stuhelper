// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_introspect_response403.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthIntrospectResponse403 _$OauthIntrospectResponse403FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthIntrospectResponse403(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthIntrospectResponse403._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthIntrospectResponse403._readExtras(
            OauthIntrospectResponse403._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthIntrospectResponse403ToJson(
  OauthIntrospectResponse403 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
