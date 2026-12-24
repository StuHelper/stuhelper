// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'group_invite.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GroupInvite _$GroupInviteFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'code',
      'code_prefix',
      'created_at',
      'expires_at',
      'id',
      'max_uses',
      'revoked_at',
      'used_count',
    ],
    requiredKeys: const [
      'code_prefix',
      'created_at',
      'expires_at',
      'id',
      'max_uses',
      'used_count',
    ],
    disallowNullValues: const [
      'code',
      'code_prefix',
      'created_at',
      'expires_at',
      'id',
      'max_uses',
      'revoked_at',
      'used_count',
    ],
  );
  return GroupInvite(
    code: json['code'] as String?,
    codePrefix: json['code_prefix'] as String,
    createdAt: GroupInvite._read_createdAt(json['created_at']),
    expiresAt: GroupInvite._read_expiresAt(json['expires_at']),
    id: json['id'] as String,
    maxUses: GroupInvite._read_maxUses(json['max_uses']),
    revokedAt: GroupInvite._read_revokedAt(json['revoked_at']),
    usedCount: GroupInvite._read_usedCount(json['used_count']),
  );
}

Map<String, dynamic> _$GroupInviteToJson(GroupInvite instance) =>
    <String, dynamic>{
      'code': ?instance.code,
      'code_prefix': instance.codePrefix,
      'created_at': ?GroupInvite._write_createdAt(instance.createdAt),
      'expires_at': ?GroupInvite._write_expiresAt(instance.expiresAt),
      'id': instance.id,
      'max_uses': ?GroupInvite._write_maxUses(instance.maxUses),
      'revoked_at': ?GroupInvite._write_revokedAt(instance.revokedAt),
      'used_count': ?GroupInvite._write_usedCount(instance.usedCount),
    };
