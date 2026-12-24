// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'favorite_move.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FavoriteMove _$FavoriteMoveFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['folder_id', 'item_ids'],
    requiredKeys: const ['folder_id', 'item_ids'],
    disallowNullValues: const ['folder_id', 'item_ids'],
  );
  return FavoriteMove(
    folderId: json['folder_id'] as String,
    itemIds: (json['item_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
  );
}

Map<String, dynamic> _$FavoriteMoveToJson(FavoriteMove instance) =>
    <String, dynamic>{
      'folder_id': instance.folderId,
      'item_ids': instance.itemIds,
    };
