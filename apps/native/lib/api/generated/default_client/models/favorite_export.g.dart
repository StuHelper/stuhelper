// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'favorite_export.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FavoriteExport _$FavoriteExportFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'delivery_purpose',
      'exported_at',
      'folders',
      'items',
      'next_after_id',
    ],
    requiredKeys: const ['delivery_purpose', 'exported_at', 'folders', 'items'],
    disallowNullValues: const [
      'delivery_purpose',
      'exported_at',
      'folders',
      'items',
      'next_after_id',
    ],
  );
  return FavoriteExport(
    deliveryPurpose: FavoriteExport._read_deliveryPurpose(
      json['delivery_purpose'],
    ),
    exportedAt: FavoriteExport._read_exportedAt(json['exported_at']),
    folders: (json['folders'] as List<dynamic>)
        .map((e) => ExportedFavoriteFolder.fromJson(e as Map<String, dynamic>))
        .toList(),
    items: (json['items'] as List<dynamic>)
        .map((e) => ExportedFavoriteItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextAfterId: json['next_after_id'] as String?,
  );
}

Map<String, dynamic> _$FavoriteExportToJson(FavoriteExport instance) =>
    <String, dynamic>{
      'delivery_purpose': ?FavoriteExport._write_deliveryPurpose(
        instance.deliveryPurpose,
      ),
      'exported_at': ?FavoriteExport._write_exportedAt(instance.exportedAt),
      'folders': instance.folders.map((e) => e.toJson()).toList(),
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_after_id': ?instance.nextAfterId,
    };
