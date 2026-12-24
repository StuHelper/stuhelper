// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_facets.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherFacets _$TeacherFacetsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['campuses', 'departments'],
    requiredKeys: const ['campuses', 'departments'],
    disallowNullValues: const ['campuses', 'departments'],
  );
  return TeacherFacets(
    campuses: (json['campuses'] as List<dynamic>)
        .map((e) => Facet.fromJson(e as Map<String, dynamic>))
        .toList(),
    departments: (json['departments'] as List<dynamic>)
        .map((e) => Facet.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$TeacherFacetsToJson(TeacherFacets instance) =>
    <String, dynamic>{
      'campuses': instance.campuses.map((e) => e.toJson()).toList(),
      'departments': instance.departments.map((e) => e.toJson()).toList(),
    };
