// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'profile_redirect.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ProfileRedirect _$ProfileRedirectFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['username'],
    requiredKeys: const ['username'],
    disallowNullValues: const ['username'],
  );
  return ProfileRedirect(username: json['username'] as String);
}

Map<String, dynamic> _$ProfileRedirectToJson(ProfileRedirect instance) =>
    <String, dynamic>{'username': instance.username};
