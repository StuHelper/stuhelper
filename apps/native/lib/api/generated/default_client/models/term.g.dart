// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'term.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Term _$TermFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'code',
      'ends_on',
      'id',
      'name',
      'revision',
      'school_id',
      'starts_on',
      'status',
    ],
    requiredKeys: const [
      'code',
      'ends_on',
      'id',
      'name',
      'revision',
      'school_id',
      'starts_on',
      'status',
    ],
    disallowNullValues: const [
      'code',
      'ends_on',
      'id',
      'name',
      'revision',
      'school_id',
      'starts_on',
      'status',
    ],
  );
  return Term(
    code: json['code'] as String,
    endsOn: json['ends_on'] as String,
    id: json['id'] as String,
    name: json['name'] as String,
    revision: Term._read_revision(json['revision']),
    schoolId: json['school_id'] as String,
    startsOn: json['starts_on'] as String,
    status: Term._read_status(json['status']),
  );
}

Map<String, dynamic> _$TermToJson(Term instance) => <String, dynamic>{
  'code': instance.code,
  'ends_on': instance.endsOn,
  'id': instance.id,
  'name': instance.name,
  'revision': ?Term._write_revision(instance.revision),
  'school_id': instance.schoolId,
  'starts_on': instance.startsOn,
  'status': ?Term._write_status(instance.status),
};
