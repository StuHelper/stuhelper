// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_delegation_user.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiDelegationUser _$WikiDelegationUserFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['display_name', 'user_id', 'username'],
    requiredKeys: const ['display_name', 'user_id', 'username'],
    disallowNullValues: const ['display_name', 'user_id', 'username'],
  );
  return WikiDelegationUser(
    displayName: json['display_name'] as String,
    userId: json['user_id'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$WikiDelegationUserToJson(WikiDelegationUser instance) =>
    <String, dynamic>{
      'display_name': instance.displayName,
      'user_id': instance.userId,
      'username': instance.username,
    };
