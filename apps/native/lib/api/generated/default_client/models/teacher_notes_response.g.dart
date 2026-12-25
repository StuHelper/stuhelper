// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_notes_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherNotesResponse _$TeacherNotesResponseFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['can_edit', 'editable_teacher_id', 'items'],
    requiredKeys: const ['can_edit', 'items'],
    disallowNullValues: const ['can_edit', 'editable_teacher_id', 'items'],
  );
  return TeacherNotesResponse(
    canEdit: json['can_edit'] as bool,
    editableTeacherId: json['editable_teacher_id'] as String?,
    items: (json['items'] as List<dynamic>)
        .map((e) => TeacherNote.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$TeacherNotesResponseToJson(
  TeacherNotesResponse instance,
) => <String, dynamic>{
  'can_edit': instance.canEdit,
  'editable_teacher_id': ?instance.editableTeacherId,
  'items': instance.items.map((e) => e.toJson()).toList(),
};
