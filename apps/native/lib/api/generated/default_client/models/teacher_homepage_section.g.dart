// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_section.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageSection _$TeacherHomepageSectionFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['html', 'title'],
    requiredKeys: const ['html', 'title'],
    disallowNullValues: const ['html', 'title'],
  );
  return TeacherHomepageSection(
    html: json['html'] as String,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$TeacherHomepageSectionToJson(
  TeacherHomepageSection instance,
) => <String, dynamic>{'html': instance.html, 'title': instance.title};
