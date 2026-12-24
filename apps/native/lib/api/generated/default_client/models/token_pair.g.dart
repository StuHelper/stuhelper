// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'token_pair.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TokenPair _$TokenPairFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'access_token',
      'expires_in',
      'refresh_expires_in',
      'refresh_token',
      'token_type',
    ],
    requiredKeys: const [
      'access_token',
      'expires_in',
      'refresh_expires_in',
      'refresh_token',
      'token_type',
    ],
    disallowNullValues: const [
      'access_token',
      'expires_in',
      'refresh_expires_in',
      'refresh_token',
      'token_type',
    ],
  );
  return TokenPair(
    accessToken: json['access_token'] as String,
    expiresIn: TokenPair._read_expiresIn(json['expires_in']),
    refreshExpiresIn: TokenPair._read_refreshExpiresIn(
      json['refresh_expires_in'],
    ),
    refreshToken: json['refresh_token'] as String,
    tokenType: json['token_type'] as String,
  );
}

Map<String, dynamic> _$TokenPairToJson(TokenPair instance) => <String, dynamic>{
  'access_token': instance.accessToken,
  'expires_in': ?TokenPair._write_expiresIn(instance.expiresIn),
  'refresh_expires_in': ?TokenPair._write_refreshExpiresIn(
    instance.refreshExpiresIn,
  ),
  'refresh_token': instance.refreshToken,
  'token_type': instance.tokenType,
};
