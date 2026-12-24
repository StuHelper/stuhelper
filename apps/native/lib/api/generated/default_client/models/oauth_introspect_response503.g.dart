// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_introspect_response503.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthIntrospectResponse503 _$OauthIntrospectResponse503FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthIntrospectResponse503(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthIntrospectResponse503._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthIntrospectResponse503._readExtras(
            OauthIntrospectResponse503._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthIntrospectResponse503ToJson(
  OauthIntrospectResponse503 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
