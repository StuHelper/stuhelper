// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'favorite_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FavoritePage _$FavoritePageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return FavoritePage(
    items: (json['items'] as List<dynamic>)
        .map((e) => FavoriteItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$FavoritePageToJson(FavoritePage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
