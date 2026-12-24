// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'token_login_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TokenLoginBody _$TokenLoginBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['client_kind', 'device_label', 'password', 'username'],
    requiredKeys: const ['client_kind', 'password', 'username'],
    disallowNullValues: const [
      'client_kind',
      'device_label',
      'password',
      'username',
    ],
  );
  return TokenLoginBody(
    clientKind: TokenLoginBody._read_clientKind(json['client_kind']),
    deviceLabel: json['device_label'] as String?,
    password: json['password'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$TokenLoginBodyToJson(TokenLoginBody instance) =>
    <String, dynamic>{
      'client_kind': ?TokenLoginBody._write_clientKind(instance.clientKind),
      'device_label': ?instance.deviceLabel,
      'password': instance.password,
      'username': instance.username,
    };
