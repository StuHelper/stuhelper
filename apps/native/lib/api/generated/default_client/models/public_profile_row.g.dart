// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'public_profile_row.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PublicProfileRow _$PublicProfileRowFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'avatar_url',
      'bio',
      'display_name',
      'preferred_school',
      'username',
    ],
    requiredKeys: const [
      'avatar_url',
      'bio',
      'display_name',
      'preferred_school',
      'username',
    ],
    disallowNullValues: const [
      'avatar_url',
      'bio',
      'display_name',
      'preferred_school',
      'username',
    ],
  );
  return PublicProfileRow(
    avatarUrl: json['avatar_url'] as String,
    bio: json['bio'] as String,
    displayName: json['display_name'] as String,
    preferredSchool: json['preferred_school'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$PublicProfileRowToJson(PublicProfileRow instance) =>
    <String, dynamic>{
      'avatar_url': instance.avatarUrl,
      'bio': instance.bio,
      'display_name': instance.displayName,
      'preferred_school': instance.preferredSchool,
      'username': instance.username,
    };
