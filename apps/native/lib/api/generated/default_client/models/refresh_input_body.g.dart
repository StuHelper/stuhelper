// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'refresh_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RefreshInputBody _$RefreshInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['refresh_token'],
    requiredKeys: const ['refresh_token'],
    disallowNullValues: const ['refresh_token'],
  );
  return RefreshInputBody(refreshToken: json['refresh_token'] as String);
}

Map<String, dynamic> _$RefreshInputBodyToJson(RefreshInputBody instance) =>
    <String, dynamic>{'refresh_token': instance.refreshToken};
