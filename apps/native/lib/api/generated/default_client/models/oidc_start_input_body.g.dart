// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'oidc_start_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OidcStartInputBody _$OidcStartInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['return_to'],
    disallowNullValues: const ['return_to'],
  );
  return OidcStartInputBody(returnTo: json['return_to'] as String?);
}

Map<String, dynamic> _$OidcStartInputBodyToJson(OidcStartInputBody instance) =>
    <String, dynamic>{'return_to': ?instance.returnTo};
