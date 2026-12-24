// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'join_group_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

JoinGroupBody _$JoinGroupBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['message'],
    disallowNullValues: const ['message'],
  );
  return JoinGroupBody(message: json['message'] as String?);
}

Map<String, dynamic> _$JoinGroupBodyToJson(JoinGroupBody instance) =>
    <String, dynamic>{'message': ?instance.message};
