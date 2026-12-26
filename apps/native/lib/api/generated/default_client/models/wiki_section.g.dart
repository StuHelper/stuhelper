// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_section.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiSection _$WikiSectionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'names', 'nav_group', 'slug', 'sort_order'],
    requiredKeys: const ['id', 'names', 'nav_group', 'slug', 'sort_order'],
    disallowNullValues: const [
      'id',
      'names',
      'nav_group',
      'slug',
      'sort_order',
    ],
  );
  return WikiSection(
    id: json['id'] as String,
    names: Map<String, String>.from(json['names'] as Map),
    navGroup: json['nav_group'] as String,
    slug: json['slug'] as String,
    sortOrder: WikiSection._read_sortOrder(json['sort_order']),
  );
}

Map<String, dynamic> _$WikiSectionToJson(WikiSection instance) =>
    <String, dynamic>{
      'id': instance.id,
      'names': instance.names,
      'nav_group': instance.navGroup,
      'slug': instance.slug,
      'sort_order': ?WikiSection._write_sortOrder(instance.sortOrder),
    };
