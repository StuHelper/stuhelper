// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'favorite_folder_fields.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FavoriteFolderFields _$FavoriteFolderFieldsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['name', 'sort_order'],
    requiredKeys: const ['name'],
    disallowNullValues: const ['name', 'sort_order'],
  );
  return FavoriteFolderFields(
    name: json['name'] as String,
    sortOrder: FavoriteFolderFields._read_sortOrder(json['sort_order']),
  );
}

Map<String, dynamic> _$FavoriteFolderFieldsToJson(
  FavoriteFolderFields instance,
) => <String, dynamic>{
  'name': instance.name,
  'sort_order': ?FavoriteFolderFields._write_sortOrder(instance.sortOrder),
};
