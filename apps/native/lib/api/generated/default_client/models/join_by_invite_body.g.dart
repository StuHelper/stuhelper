// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'join_by_invite_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

JoinByInviteBody _$JoinByInviteBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['code'],
    requiredKeys: const ['code'],
    disallowNullValues: const ['code'],
  );
  return JoinByInviteBody(code: json['code'] as String);
}

Map<String, dynamic> _$JoinByInviteBodyToJson(JoinByInviteBody instance) =>
    <String, dynamic>{'code': instance.code};
