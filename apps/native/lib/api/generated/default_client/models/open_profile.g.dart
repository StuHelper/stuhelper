// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'open_profile.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OpenProfile _$OpenProfileFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'avatar_url',
      'display_name',
      'id',
      'preferred_school',
      'username',
    ],
    requiredKeys: const [
      'avatar_url',
      'display_name',
      'id',
      'preferred_school',
      'username',
    ],
    disallowNullValues: const [
      'avatar_url',
      'display_name',
      'id',
      'preferred_school',
      'username',
    ],
  );
  return OpenProfile(
    avatarUrl: json['avatar_url'] as String,
    displayName: json['display_name'] as String,
    id: json['id'] as String,
    preferredSchool: json['preferred_school'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$OpenProfileToJson(OpenProfile instance) =>
    <String, dynamic>{
      'avatar_url': instance.avatarUrl,
      'display_name': instance.displayName,
      'id': instance.id,
      'preferred_school': instance.preferredSchool,
      'username': instance.username,
    };
