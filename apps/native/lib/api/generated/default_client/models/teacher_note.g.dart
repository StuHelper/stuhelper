// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_note.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherNote _$TeacherNoteFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'assessment',
      'created_at',
      'id',
      'mine',
      'office_hours',
      'references_text',
      'revision',
      'teacher_id',
      'teacher_name',
      'teacher_short_code',
      'updated_at',
    ],
    requiredKeys: const [
      'assessment',
      'created_at',
      'id',
      'mine',
      'office_hours',
      'references_text',
      'revision',
      'teacher_id',
      'teacher_name',
      'teacher_short_code',
      'updated_at',
    ],
    disallowNullValues: const [
      'assessment',
      'created_at',
      'id',
      'mine',
      'office_hours',
      'references_text',
      'revision',
      'teacher_id',
      'teacher_name',
      'teacher_short_code',
      'updated_at',
    ],
  );
  return TeacherNote(
    assessment: json['assessment'] as String,
    createdAt: TeacherNote._read_createdAt(json['created_at']),
    id: json['id'] as String,
    mine: json['mine'] as bool,
    officeHours: json['office_hours'] as String,
    referencesText: json['references_text'] as String,
    revision: TeacherNote._read_revision(json['revision']),
    teacherId: json['teacher_id'] as String,
    teacherName: json['teacher_name'] as String,
    teacherShortCode: json['teacher_short_code'] as String,
    updatedAt: TeacherNote._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$TeacherNoteToJson(TeacherNote instance) =>
    <String, dynamic>{
      'assessment': instance.assessment,
      'created_at': ?TeacherNote._write_createdAt(instance.createdAt),
      'id': instance.id,
      'mine': instance.mine,
      'office_hours': instance.officeHours,
      'references_text': instance.referencesText,
      'revision': ?TeacherNote._write_revision(instance.revision),
      'teacher_id': instance.teacherId,
      'teacher_name': instance.teacherName,
      'teacher_short_code': instance.teacherShortCode,
      'updated_at': ?TeacherNote._write_updatedAt(instance.updatedAt),
    };
