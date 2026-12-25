// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_note_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherNoteBody _$TeacherNoteBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['assessment', 'office_hours', 'references_text'],
    disallowNullValues: const ['assessment', 'office_hours', 'references_text'],
  );
  return TeacherNoteBody(
    assessment: json['assessment'] as String?,
    officeHours: json['office_hours'] as String?,
    referencesText: json['references_text'] as String?,
  );
}

Map<String, dynamic> _$TeacherNoteBodyToJson(TeacherNoteBody instance) =>
    <String, dynamic>{
      'assessment': ?instance.assessment,
      'office_hours': ?instance.officeHours,
      'references_text': ?instance.referencesText,
    };
