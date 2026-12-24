// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'favorite_selection.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FavoriteSelection _$FavoriteSelectionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['item_ids'],
    requiredKeys: const ['item_ids'],
    disallowNullValues: const ['item_ids'],
  );
  return FavoriteSelection(
    itemIds: (json['item_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
  );
}

Map<String, dynamic> _$FavoriteSelectionToJson(FavoriteSelection instance) =>
    <String, dynamic>{'item_ids': instance.itemIds};
