// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'change.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Change _$ChangeFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'reason', 'school', 'value'],
    requiredKeys: const ['expected_revision', 'value'],
    disallowNullValues: const ['expected_revision', 'reason', 'school'],
  );
  return Change(
    expectedRevision: Change._read_expectedRevision(json['expected_revision']),
    reason: json['reason'] as String?,
    school: json['school'] as String?,
    value: json['value'],
  );
}

Map<String, dynamic> _$ChangeToJson(Change instance) => <String, dynamic>{
  'expected_revision': ?Change._write_expectedRevision(
    instance.expectedRevision,
  ),
  'reason': ?instance.reason,
  'school': ?instance.school,
  'value': instance.value,
};
