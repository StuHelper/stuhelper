// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'favorite_folder.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FavoriteFolder _$FavoriteFolderFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'is_default', 'name', 'revision', 'sort_order'],
    requiredKeys: const ['id', 'is_default', 'name', 'revision', 'sort_order'],
    disallowNullValues: const [
      'id',
      'is_default',
      'name',
      'revision',
      'sort_order',
    ],
  );
  return FavoriteFolder(
    id: json['id'] as String,
    isDefault: json['is_default'] as bool,
    name: json['name'] as String,
    revision: FavoriteFolder._read_revision(json['revision']),
    sortOrder: FavoriteFolder._read_sortOrder(json['sort_order']),
  );
}

Map<String, dynamic> _$FavoriteFolderToJson(FavoriteFolder instance) =>
    <String, dynamic>{
      'id': instance.id,
      'is_default': instance.isDefault,
      'name': instance.name,
      'revision': ?FavoriteFolder._write_revision(instance.revision),
      'sort_order': ?FavoriteFolder._write_sortOrder(instance.sortOrder),
    };
