// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'intake_change_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

IntakeChangeBody _$IntakeChangeBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'external_admissions',
      'reason',
      'restricted_intake',
      'revision',
    ],
    requiredKeys: const [
      'external_admissions',
      'restricted_intake',
      'revision',
    ],
    disallowNullValues: const [
      'external_admissions',
      'reason',
      'restricted_intake',
      'revision',
    ],
  );
  return IntakeChangeBody(
    externalAdmissions: json['external_admissions'] as bool,
    reason: json['reason'] as String?,
    restrictedIntake: json['restricted_intake'] as bool,
    revision: IntakeChangeBody._read_revision(json['revision']),
  );
}

Map<String, dynamic> _$IntakeChangeBodyToJson(IntakeChangeBody instance) =>
    <String, dynamic>{
      'external_admissions': instance.externalAdmissions,
      'reason': ?instance.reason,
      'restricted_intake': instance.restrictedIntake,
      'revision': ?IntakeChangeBody._write_revision(instance.revision),
    };
