// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'package_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PackageResult _$PackageResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['download_path', 'id'],
    requiredKeys: const ['download_path', 'id'],
    disallowNullValues: const ['download_path', 'id'],
  );
  return PackageResult(
    downloadPath: json['download_path'] as String,
    id: json['id'] as String,
  );
}

Map<String, dynamic> _$PackageResultToJson(PackageResult instance) =>
    <String, dynamic>{
      'download_path': instance.downloadPath,
      'id': instance.id,
    };
