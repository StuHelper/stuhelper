// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'homepage_field_override.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

HomepageFieldOverride _$HomepageFieldOverrideFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['fields', 'sections', 'supervisors', 'text'],
    disallowNullValues: const ['fields', 'sections', 'supervisors', 'text'],
  );
  return HomepageFieldOverride(
    fields: (json['fields'] as List<dynamic>?)
        ?.map((e) => TeacherHomepageField.fromJson(e as Map<String, dynamic>))
        .toList(),
    sections: (json['sections'] as List<dynamic>?)
        ?.map((e) => TeacherHomepageSection.fromJson(e as Map<String, dynamic>))
        .toList(),
    supervisors: (json['supervisors'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    text: json['text'] as String?,
  );
}

Map<String, dynamic> _$HomepageFieldOverrideToJson(
  HomepageFieldOverride instance,
) => <String, dynamic>{
  'fields': ?instance.fields?.map((e) => e.toJson()).toList(),
  'sections': ?instance.sections?.map((e) => e.toJson()).toList(),
  'supervisors': ?instance.supervisors,
  'text': ?instance.text,
};
