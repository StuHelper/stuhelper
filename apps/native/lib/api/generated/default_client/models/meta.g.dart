// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'meta.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Meta _$MetaFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'categories',
      'max_bytes',
      'max_files',
      'upload_enabled',
    ],
    requiredKeys: const [
      'categories',
      'max_bytes',
      'max_files',
      'upload_enabled',
    ],
    disallowNullValues: const [
      'categories',
      'max_bytes',
      'max_files',
      'upload_enabled',
    ],
  );
  return Meta(
    categories: (json['categories'] as List<dynamic>)
        .map((e) => TaxonomyItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    maxBytes: Meta._read_maxBytes(json['max_bytes']),
    maxFiles: Meta._read_maxFiles(json['max_files']),
    uploadEnabled: json['upload_enabled'] as bool,
  );
}

Map<String, dynamic> _$MetaToJson(Meta instance) => <String, dynamic>{
  'categories': instance.categories.map((e) => e.toJson()).toList(),
  'max_bytes': ?Meta._write_maxBytes(instance.maxBytes),
  'max_files': ?Meta._write_maxFiles(instance.maxFiles),
  'upload_enabled': instance.uploadEnabled,
};
