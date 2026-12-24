// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_invite_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateInviteBody _$CreateInviteBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expires_days', 'max_uses'],
    disallowNullValues: const ['expires_days', 'max_uses'],
  );
  return CreateInviteBody(
    expiresDays: CreateInviteBody._read_expiresDays(json['expires_days']),
    maxUses: CreateInviteBody._read_maxUses(json['max_uses']),
  );
}

Map<String, dynamic> _$CreateInviteBodyToJson(
  CreateInviteBody instance,
) => <String, dynamic>{
  'expires_days': ?CreateInviteBody._write_expiresDays(instance.expiresDays),
  'max_uses': ?CreateInviteBody._write_maxUses(instance.maxUses),
};
