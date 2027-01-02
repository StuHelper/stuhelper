// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'catalog_imports.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CatalogImports _$CatalogImportsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items'],
  );
  return CatalogImports(
    items: (json['items'] as List<dynamic>)
        .map((e) => CatalogImport.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$CatalogImportsToJson(CatalogImports instance) =>
    <String, dynamic>{'items': instance.items.map((e) => e.toJson()).toList()};
