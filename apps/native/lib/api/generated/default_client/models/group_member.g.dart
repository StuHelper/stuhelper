// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'group_member.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GroupMember _$GroupMemberFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'avatar_url',
      'display_name',
      'joined_at',
      'role',
      'user_id',
      'username',
    ],
    requiredKeys: const [
      'avatar_url',
      'display_name',
      'joined_at',
      'role',
      'user_id',
      'username',
    ],
    disallowNullValues: const [
      'avatar_url',
      'display_name',
      'joined_at',
      'role',
      'user_id',
      'username',
    ],
  );
  return GroupMember(
    avatarUrl: json['avatar_url'] as String,
    displayName: json['display_name'] as String,
    joinedAt: GroupMember._read_joinedAt(json['joined_at']),
    role: GroupMember._read_role(json['role']),
    userId: json['user_id'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$GroupMemberToJson(GroupMember instance) =>
    <String, dynamic>{
      'avatar_url': instance.avatarUrl,
      'display_name': instance.displayName,
      'joined_at': ?GroupMember._write_joinedAt(instance.joinedAt),
      'role': ?GroupMember._write_role(instance.role),
      'user_id': instance.userId,
      'username': instance.username,
    };
