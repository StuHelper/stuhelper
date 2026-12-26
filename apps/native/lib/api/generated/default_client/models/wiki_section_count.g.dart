// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_section_count.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiSectionCount _$WikiSectionCountFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'id',
      'names',
      'nav_group',
      'page_count',
      'slug',
      'sort_order',
    ],
    requiredKeys: const [
      'id',
      'names',
      'nav_group',
      'page_count',
      'slug',
      'sort_order',
    ],
    disallowNullValues: const [
      'id',
      'names',
      'nav_group',
      'page_count',
      'slug',
      'sort_order',
    ],
  );
  return WikiSectionCount(
    id: json['id'] as String,
    names: Map<String, String>.from(json['names'] as Map),
    navGroup: json['nav_group'] as String,
    pageCount: WikiSectionCount._read_pageCount(json['page_count']),
    slug: json['slug'] as String,
    sortOrder: WikiSectionCount._read_sortOrder(json['sort_order']),
  );
}

Map<String, dynamic> _$WikiSectionCountToJson(WikiSectionCount instance) =>
    <String, dynamic>{
      'id': instance.id,
      'names': instance.names,
      'nav_group': instance.navGroup,
      'page_count': ?WikiSectionCount._write_pageCount(instance.pageCount),
      'slug': instance.slug,
      'sort_order': ?WikiSectionCount._write_sortOrder(instance.sortOrder),
    };
