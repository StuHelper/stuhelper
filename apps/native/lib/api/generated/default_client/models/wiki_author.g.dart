// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_author.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiAuthor _$WikiAuthorFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['display_name', 'username'],
    requiredKeys: const ['display_name', 'username'],
    disallowNullValues: const ['display_name', 'username'],
  );
  return WikiAuthor(
    displayName: json['display_name'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$WikiAuthorToJson(WikiAuthor instance) =>
    <String, dynamic>{
      'display_name': instance.displayName,
      'username': instance.username,
    };
