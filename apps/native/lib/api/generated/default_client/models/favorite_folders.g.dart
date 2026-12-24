// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'favorite_folders.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FavoriteFolders _$FavoriteFoldersFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return FavoriteFolders(
    items: (json['items'] as List<dynamic>)
        .map((e) => FavoriteFolder.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$FavoriteFoldersToJson(FavoriteFolders instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
