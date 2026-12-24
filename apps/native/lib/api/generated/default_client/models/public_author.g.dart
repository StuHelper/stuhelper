// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'public_author.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PublicAuthor _$PublicAuthorFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['avatar_url', 'display_name', 'username'],
    requiredKeys: const ['avatar_url', 'display_name', 'username'],
    disallowNullValues: const ['avatar_url', 'display_name', 'username'],
  );
  return PublicAuthor(
    avatarUrl: json['avatar_url'] as String,
    displayName: json['display_name'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$PublicAuthorToJson(PublicAuthor instance) =>
    <String, dynamic>{
      'avatar_url': instance.avatarUrl,
      'display_name': instance.displayName,
      'username': instance.username,
    };
