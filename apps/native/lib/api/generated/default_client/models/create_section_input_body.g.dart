// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_section_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateSectionInputBody _$CreateSectionInputBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['names', 'nav_group', 'reason', 'slug', 'sort_order'],
    requiredKeys: const ['names', 'slug'],
    disallowNullValues: const [
      'names',
      'nav_group',
      'reason',
      'slug',
      'sort_order',
    ],
  );
  return CreateSectionInputBody(
    names: Map<String, String>.from(json['names'] as Map),
    navGroup: json['nav_group'] as String?,
    reason: json['reason'] as String?,
    slug: json['slug'] as String,
    sortOrder: CreateSectionInputBody._read_sortOrder(json['sort_order']),
  );
}

Map<String, dynamic> _$CreateSectionInputBodyToJson(
  CreateSectionInputBody instance,
) => <String, dynamic>{
  'names': instance.names,
  'nav_group': ?instance.navGroup,
  'reason': ?instance.reason,
  'slug': instance.slug,
  'sort_order': ?CreateSectionInputBody._write_sortOrder(instance.sortOrder),
};
