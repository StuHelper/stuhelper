// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'composer.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Composer _$ComposerFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'draft_ids',
      'eligible',
      'enrolled_teacher_ids',
      'enrolled_term_id',
      'enrollment_status',
      'enrollment_sync_active',
      'enrollment_verified',
      'entry_ids',
      'target_id',
      'teacher_reply_signature',
      'teachers',
      'term_teacher_ids',
      'terms',
    ],
    requiredKeys: const [
      'draft_ids',
      'eligible',
      'enrolled_teacher_ids',
      'enrollment_sync_active',
      'enrollment_verified',
      'entry_ids',
      'target_id',
      'teachers',
      'term_teacher_ids',
      'terms',
    ],
    disallowNullValues: const [
      'draft_ids',
      'eligible',
      'enrolled_teacher_ids',
      'enrolled_term_id',
      'enrollment_status',
      'enrollment_sync_active',
      'enrollment_verified',
      'entry_ids',
      'target_id',
      'teacher_reply_signature',
      'teachers',
      'term_teacher_ids',
      'terms',
    ],
  );
  return Composer(
    draftIds: (json['draft_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    eligible: json['eligible'] as bool,
    enrolledTeacherIds: (json['enrolled_teacher_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    enrolledTermId: json['enrolled_term_id'] as String?,
    enrollmentStatus: Composer._read_enrollmentStatus(
      json['enrollment_status'],
    ),
    enrollmentSyncActive: json['enrollment_sync_active'] as bool,
    enrollmentVerified: json['enrollment_verified'] as bool,
    entryIds: (json['entry_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    targetId: json['target_id'] as String,
    teacherReplySignature: json['teacher_reply_signature'] as String?,
    teachers: (json['teachers'] as List<dynamic>)
        .map((e) => ReviewTeacher.fromJson(e as Map<String, dynamic>))
        .toList(),
    termTeacherIds: (json['term_teacher_ids'] as Map<String, dynamic>).map(
      (k, e) =>
          MapEntry(k, (e as List<dynamic>?)?.map((e) => e as String).toList()),
    ),
    terms: (json['terms'] as List<dynamic>)
        .map((e) => Term.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$ComposerToJson(Composer instance) => <String, dynamic>{
  'draft_ids': instance.draftIds,
  'eligible': instance.eligible,
  'enrolled_teacher_ids': instance.enrolledTeacherIds,
  'enrolled_term_id': ?instance.enrolledTermId,
  'enrollment_status': ?Composer._write_enrollmentStatus(
    instance.enrollmentStatus,
  ),
  'enrollment_sync_active': instance.enrollmentSyncActive,
  'enrollment_verified': instance.enrollmentVerified,
  'entry_ids': instance.entryIds,
  'target_id': instance.targetId,
  'teacher_reply_signature': ?instance.teacherReplySignature,
  'teachers': instance.teachers.map((e) => e.toJson()).toList(),
  'term_teacher_ids': instance.termTeacherIds,
  'terms': instance.terms.map((e) => e.toJson()).toList(),
};
