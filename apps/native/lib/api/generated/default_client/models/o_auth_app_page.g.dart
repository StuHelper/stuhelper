// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'o_auth_app_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OAuthAppPage _$OAuthAppPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return OAuthAppPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => OAuthApp.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$OAuthAppPageToJson(OAuthAppPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
