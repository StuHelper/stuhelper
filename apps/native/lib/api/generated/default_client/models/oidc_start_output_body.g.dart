// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oidc_start_output_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OidcStartOutputBody _$OidcStartOutputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['authorization_url'],
    requiredKeys: const ['authorization_url'],
    disallowNullValues: const ['authorization_url'],
  );
  return OidcStartOutputBody(
    authorizationUrl: json['authorization_url'] as String,
  );
}

Map<String, dynamic> _$OidcStartOutputBodyToJson(
  OidcStartOutputBody instance,
) => <String, dynamic>{'authorization_url': instance.authorizationUrl};
