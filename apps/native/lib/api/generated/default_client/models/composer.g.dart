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
      'entry_ids',
      'target_id',
      'teachers',
      'terms',
    ],
    requiredKeys: const [
      'draft_ids',
      'eligible',
      'entry_ids',
      'target_id',
      'teachers',
      'terms',
    ],
    disallowNullValues: const [
      'draft_ids',
      'eligible',
      'entry_ids',
      'target_id',
      'teachers',
      'terms',
    ],
  );
  return Composer(
    draftIds: (json['draft_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    eligible: json['eligible'] as bool,
    entryIds: (json['entry_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    targetId: json['target_id'] as String,
    teachers: (json['teachers'] as List<dynamic>)
        .map((e) => ReviewTeacher.fromJson(e as Map<String, dynamic>))
        .toList(),
    terms: (json['terms'] as List<dynamic>)
        .map((e) => Term.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$ComposerToJson(Composer instance) => <String, dynamic>{
  'draft_ids': instance.draftIds,
  'eligible': instance.eligible,
  'entry_ids': instance.entryIds,
  'target_id': instance.targetId,
  'teachers': instance.teachers.map((e) => e.toJson()).toList(),
  'terms': instance.terms.map((e) => e.toJson()).toList(),
};
