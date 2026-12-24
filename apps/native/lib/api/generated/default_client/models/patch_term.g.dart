// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'patch_term.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PatchTerm _$PatchTermFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'code',
      'ends_on',
      'expected_revision',
      'name',
      'reason',
      'starts_on',
      'status',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'code',
      'ends_on',
      'expected_revision',
      'name',
      'reason',
      'starts_on',
      'status',
    ],
  );
  return PatchTerm(
    code: json['code'] as String?,
    endsOn: json['ends_on'] as String?,
    expectedRevision: PatchTerm._read_expectedRevision(
      json['expected_revision'],
    ),
    name: json['name'] as String?,
    reason: json['reason'] as String?,
    startsOn: json['starts_on'] as String?,
    status: PatchTerm._read_status(json['status']),
  );
}

Map<String, dynamic> _$PatchTermToJson(PatchTerm instance) => <String, dynamic>{
  'code': ?instance.code,
  'ends_on': ?instance.endsOn,
  'expected_revision': ?PatchTerm._write_expectedRevision(
    instance.expectedRevision,
  ),
  'name': ?instance.name,
  'reason': ?instance.reason,
  'starts_on': ?instance.startsOn,
  'status': ?PatchTerm._write_status(instance.status),
};
