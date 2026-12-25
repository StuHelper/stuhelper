// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_sites_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageSitesResponse _$TeacherHomepageSitesResponseFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['available_adapters', 'items'],
    requiredKeys: const ['available_adapters', 'items'],
    disallowNullValues: const ['available_adapters', 'items'],
  );
  return TeacherHomepageSitesResponse(
    availableAdapters: (json['available_adapters'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    items: (json['items'] as List<dynamic>)
        .map((e) => TeacherHomepageSite.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$TeacherHomepageSitesResponseToJson(
  TeacherHomepageSitesResponse instance,
) => <String, dynamic>{
  'available_adapters': instance.availableAdapters,
  'items': instance.items.map((e) => e.toJson()).toList(),
};
