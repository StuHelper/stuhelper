// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'revoke_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RevokeInputBody _$RevokeInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['access_token', 'refresh_token'],
    disallowNullValues: const ['access_token', 'refresh_token'],
  );
  return RevokeInputBody(
    accessToken: json['access_token'] as String?,
    refreshToken: json['refresh_token'] as String?,
  );
}

Map<String, dynamic> _$RevokeInputBodyToJson(RevokeInputBody instance) =>
    <String, dynamic>{
      'access_token': ?instance.accessToken,
      'refresh_token': ?instance.refreshToken,
    };
