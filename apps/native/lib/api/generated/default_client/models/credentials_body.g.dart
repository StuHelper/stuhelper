// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'credentials_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CredentialsBody _$CredentialsBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['password', 'username'],
    requiredKeys: const ['password', 'username'],
    disallowNullValues: const ['password', 'username'],
  );
  return CredentialsBody(
    password: json['password'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$CredentialsBodyToJson(CredentialsBody instance) =>
    <String, dynamic>{
      'password': instance.password,
      'username': instance.username,
    };
