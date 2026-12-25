// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'exported_favorite_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ExportedFavoriteItem _$ExportedFavoriteItemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'available',
      'created_at',
      'current_code',
      'current_title',
      'folder_id',
      'id',
      'route_path',
      'school_slug',
      'target_code',
      'target_id',
      'target_kind',
      'title_snapshot',
      'updated_at',
    ],
    requiredKeys: const [
      'available',
      'created_at',
      'current_code',
      'current_title',
      'folder_id',
      'id',
      'school_slug',
      'target_code',
      'target_id',
      'target_kind',
      'title_snapshot',
      'updated_at',
    ],
    disallowNullValues: const [
      'available',
      'created_at',
      'current_code',
      'current_title',
      'folder_id',
      'id',
      'route_path',
      'school_slug',
      'target_code',
      'target_id',
      'target_kind',
      'title_snapshot',
      'updated_at',
    ],
  );
  return ExportedFavoriteItem(
    available: json['available'] as bool,
    createdAt: ExportedFavoriteItem._read_createdAt(json['created_at']),
    currentCode: json['current_code'] as String,
    currentTitle: json['current_title'] as String,
    folderId: json['folder_id'] as String,
    id: json['id'] as String,
    routePath: json['route_path'] as String?,
    schoolSlug: json['school_slug'] as String,
    targetCode: json['target_code'] as String,
    targetId: json['target_id'] as String,
    targetKind: json['target_kind'] as String,
    titleSnapshot: json['title_snapshot'] as String,
    updatedAt: ExportedFavoriteItem._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$ExportedFavoriteItemToJson(
  ExportedFavoriteItem instance,
) => <String, dynamic>{
  'available': instance.available,
  'created_at': ?ExportedFavoriteItem._write_createdAt(instance.createdAt),
  'current_code': instance.currentCode,
  'current_title': instance.currentTitle,
  'folder_id': instance.folderId,
  'id': instance.id,
  'route_path': ?instance.routePath,
  'school_slug': instance.schoolSlug,
  'target_code': instance.targetCode,
  'target_id': instance.targetId,
  'target_kind': instance.targetKind,
  'title_snapshot': instance.titleSnapshot,
  'updated_at': ?ExportedFavoriteItem._write_updatedAt(instance.updatedAt),
};
