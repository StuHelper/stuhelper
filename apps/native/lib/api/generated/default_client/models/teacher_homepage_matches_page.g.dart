// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_matches_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageMatchesPage _$TeacherHomepageMatchesPageFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return TeacherHomepageMatchesPage(
    items: (json['items'] as List<dynamic>)
        .map(
          (e) => TeacherHomepageMatchItem.fromJson(e as Map<String, dynamic>),
        )
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$TeacherHomepageMatchesPageToJson(
  TeacherHomepageMatchesPage instance,
) => <String, dynamic>{
  'items': instance.items.map((e) => e.toJson()).toList(),
  'next_cursor': ?instance.nextCursor,
};
