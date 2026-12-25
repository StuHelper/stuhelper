// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_field.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageField _$TeacherHomepageFieldFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['label', 'value'],
    requiredKeys: const ['label', 'value'],
    disallowNullValues: const ['label', 'value'],
  );
  return TeacherHomepageField(
    label: json['label'] as String,
    value: json['value'] as String,
  );
}

Map<String, dynamic> _$TeacherHomepageFieldToJson(
  TeacherHomepageField instance,
) => <String, dynamic>{'label': instance.label, 'value': instance.value};
