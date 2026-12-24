// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'course_facets.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CourseFacets _$CourseFacetsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['campuses', 'categories', 'departments', 'natures'],
    requiredKeys: const ['campuses', 'categories', 'departments', 'natures'],
    disallowNullValues: const [
      'campuses',
      'categories',
      'departments',
      'natures',
    ],
  );
  return CourseFacets(
    campuses: (json['campuses'] as List<dynamic>)
        .map((e) => Facet.fromJson(e as Map<String, dynamic>))
        .toList(),
    categories: (json['categories'] as List<dynamic>)
        .map((e) => Facet.fromJson(e as Map<String, dynamic>))
        .toList(),
    departments: (json['departments'] as List<dynamic>)
        .map((e) => Facet.fromJson(e as Map<String, dynamic>))
        .toList(),
    natures: (json['natures'] as List<dynamic>)
        .map((e) => Facet.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$CourseFacetsToJson(CourseFacets instance) =>
    <String, dynamic>{
      'campuses': instance.campuses.map((e) => e.toJson()).toList(),
      'categories': instance.categories.map((e) => e.toJson()).toList(),
      'departments': instance.departments.map((e) => e.toJson()).toList(),
      'natures': instance.natures.map((e) => e.toJson()).toList(),
    };
