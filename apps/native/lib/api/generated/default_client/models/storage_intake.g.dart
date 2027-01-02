// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'storage_intake.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

StorageIntake _$StorageIntakeFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['external_admissions', 'restricted_intake', 'revision'],
    requiredKeys: const [
      'external_admissions',
      'restricted_intake',
      'revision',
    ],
    disallowNullValues: const [
      'external_admissions',
      'restricted_intake',
      'revision',
    ],
  );
  return StorageIntake(
    externalAdmissions: json['external_admissions'] as bool,
    restrictedIntake: json['restricted_intake'] as bool,
    revision: StorageIntake._read_revision(json['revision']),
  );
}

Map<String, dynamic> _$StorageIntakeToJson(StorageIntake instance) =>
    <String, dynamic>{
      'external_admissions': instance.externalAdmissions,
      'restricted_intake': instance.restrictedIntake,
      'revision': ?StorageIntake._write_revision(instance.revision),
    };
