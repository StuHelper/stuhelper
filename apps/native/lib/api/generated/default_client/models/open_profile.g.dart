// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'open_profile.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OpenProfile _$OpenProfileFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['display_name', 'sub'],
    requiredKeys: const ['sub'],
    disallowNullValues: const ['display_name', 'sub'],
  );
  return OpenProfile(
    displayName: json['display_name'] as String?,
    sub: json['sub'] as String,
  );
}

Map<String, dynamic> _$OpenProfileToJson(OpenProfile instance) =>
    <String, dynamic>{
      'display_name': ?instance.displayName,
      'sub': instance.sub,
    };
