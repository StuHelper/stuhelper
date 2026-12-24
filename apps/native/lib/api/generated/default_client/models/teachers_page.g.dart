// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teachers_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeachersPage _$TeachersPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['facets', 'items', 'next_cursor', 'total'],
    requiredKeys: const ['facets', 'items', 'next_cursor', 'total'],
    disallowNullValues: const ['facets', 'items', 'next_cursor', 'total'],
  );
  return TeachersPage(
    facets: TeacherFacets.fromJson(json['facets'] as Map<String, dynamic>),
    items: (json['items'] as List<dynamic>)
        .map((e) => TeacherItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String,
    total: TeachersPage._read_total(json['total']),
  );
}

Map<String, dynamic> _$TeachersPageToJson(TeachersPage instance) =>
    <String, dynamic>{
      'facets': instance.facets.toJson(),
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': instance.nextCursor,
      'total': ?TeachersPage._write_total(instance.total),
    };
