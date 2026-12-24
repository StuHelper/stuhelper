// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'community_author.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommunityAuthor _$CommunityAuthorFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['avatar_url', 'display_name', 'username'],
    requiredKeys: const ['avatar_url', 'display_name', 'username'],
    disallowNullValues: const ['avatar_url', 'display_name', 'username'],
  );
  return CommunityAuthor(
    avatarUrl: json['avatar_url'] as String,
    displayName: json['display_name'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$CommunityAuthorToJson(CommunityAuthor instance) =>
    <String, dynamic>{
      'avatar_url': instance.avatarUrl,
      'display_name': instance.displayName,
      'username': instance.username,
    };
