// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'exported_favorite_folder.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ExportedFavoriteFolder _$ExportedFavoriteFolderFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'created_at',
      'id',
      'is_default',
      'name',
      'revision',
      'sort_order',
      'updated_at',
    ],
    requiredKeys: const [
      'created_at',
      'id',
      'is_default',
      'name',
      'revision',
      'sort_order',
      'updated_at',
    ],
    disallowNullValues: const [
      'created_at',
      'id',
      'is_default',
      'name',
      'revision',
      'sort_order',
      'updated_at',
    ],
  );
  return ExportedFavoriteFolder(
    createdAt: ExportedFavoriteFolder._read_createdAt(json['created_at']),
    id: json['id'] as String,
    isDefault: json['is_default'] as bool,
    name: json['name'] as String,
    revision: ExportedFavoriteFolder._read_revision(json['revision']),
    sortOrder: ExportedFavoriteFolder._read_sortOrder(json['sort_order']),
    updatedAt: ExportedFavoriteFolder._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$ExportedFavoriteFolderToJson(
  ExportedFavoriteFolder instance,
) => <String, dynamic>{
  'created_at': ?ExportedFavoriteFolder._write_createdAt(instance.createdAt),
  'id': instance.id,
  'is_default': instance.isDefault,
  'name': instance.name,
  'revision': ?ExportedFavoriteFolder._write_revision(instance.revision),
  'sort_order': ?ExportedFavoriteFolder._write_sortOrder(instance.sortOrder),
  'updated_at': ?ExportedFavoriteFolder._write_updatedAt(instance.updatedAt),
};
