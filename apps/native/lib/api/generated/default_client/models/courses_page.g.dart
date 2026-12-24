// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'courses_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CoursesPage _$CoursesPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['facets', 'items', 'next_cursor', 'total'],
    requiredKeys: const ['facets', 'items', 'next_cursor', 'total'],
    disallowNullValues: const ['facets', 'items', 'next_cursor', 'total'],
  );
  return CoursesPage(
    facets: CourseFacets.fromJson(json['facets'] as Map<String, dynamic>),
    items: (json['items'] as List<dynamic>)
        .map((e) => CourseItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String,
    total: CoursesPage._read_total(json['total']),
  );
}

Map<String, dynamic> _$CoursesPageToJson(CoursesPage instance) =>
    <String, dynamic>{
      'facets': instance.facets.toJson(),
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': instance.nextCursor,
      'total': ?CoursesPage._write_total(instance.total),
    };
