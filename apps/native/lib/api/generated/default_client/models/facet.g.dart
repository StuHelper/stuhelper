// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'facet.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Facet _$FacetFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['count', 'id', 'localized_names', 'name', 'slug'],
    requiredKeys: const ['count', 'id', 'name'],
    disallowNullValues: const [
      'count',
      'id',
      'localized_names',
      'name',
      'slug',
    ],
  );
  return Facet(
    count: Facet._read_count(json['count']),
    id: json['id'] as String,
    localizedNames: (json['localized_names'] as Map<String, dynamic>?)?.map(
      (k, e) => MapEntry(k, e as String),
    ),
    name: json['name'] as String,
    slug: json['slug'] as String?,
  );
}

Map<String, dynamic> _$FacetToJson(Facet instance) => <String, dynamic>{
  'count': ?Facet._write_count(instance.count),
  'id': instance.id,
  'localized_names': ?instance.localizedNames,
  'name': instance.name,
  'slug': ?instance.slug,
};
