// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'favorite_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FavoriteItem _$FavoriteItemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'available',
      'folder_id',
      'id',
      'revision',
      'school_slug',
      'target_code',
      'target_id',
      'target_kind',
      'title_snapshot',
    ],
    requiredKeys: const [
      'available',
      'folder_id',
      'id',
      'revision',
      'school_slug',
      'target_code',
      'target_id',
      'target_kind',
      'title_snapshot',
    ],
    disallowNullValues: const [
      'available',
      'folder_id',
      'id',
      'revision',
      'school_slug',
      'target_code',
      'target_id',
      'target_kind',
      'title_snapshot',
    ],
  );
  return FavoriteItem(
    available: json['available'] as bool,
    folderId: json['folder_id'] as String,
    id: json['id'] as String,
    revision: FavoriteItem._read_revision(json['revision']),
    schoolSlug: json['school_slug'] as String,
    targetCode: json['target_code'] as String,
    targetId: json['target_id'] as String,
    targetKind: FavoriteItem._read_targetKind(json['target_kind']),
    titleSnapshot: json['title_snapshot'] as String,
  );
}

Map<String, dynamic> _$FavoriteItemToJson(FavoriteItem instance) =>
    <String, dynamic>{
      'available': instance.available,
      'folder_id': instance.folderId,
      'id': instance.id,
      'revision': ?FavoriteItem._write_revision(instance.revision),
      'school_slug': instance.schoolSlug,
      'target_code': instance.targetCode,
      'target_id': instance.targetId,
      'target_kind': ?FavoriteItem._write_targetKind(instance.targetKind),
      'title_snapshot': instance.titleSnapshot,
    };
