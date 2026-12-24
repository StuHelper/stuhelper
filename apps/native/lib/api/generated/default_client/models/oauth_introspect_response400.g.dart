// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oauth_introspect_response400.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OauthIntrospectResponse400 _$OauthIntrospectResponse400FromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['error'],
    disallowNullValues: const ['error', 'error_description'],
  );
  return OauthIntrospectResponse400(
    error: json['error'] as String,
    errorDescription: json['error_description'] as String?,
    additionalProperties:
        OauthIntrospectResponse400._extras(json, 'additionalProperties') == null
        ? const {}
        : OauthIntrospectResponse400._readExtras(
            OauthIntrospectResponse400._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$OauthIntrospectResponse400ToJson(
  OauthIntrospectResponse400 instance,
) => <String, dynamic>{
  'error': instance.error,
  'error_description': ?instance.errorDescription,
};
