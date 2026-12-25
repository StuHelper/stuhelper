// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'legal_variable.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

LegalVariable _$LegalVariableFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'description',
      'key',
      'revision',
      'updated_at',
      'updated_by',
      'value',
    ],
    requiredKeys: const [
      'description',
      'key',
      'revision',
      'updated_at',
      'value',
    ],
    disallowNullValues: const [
      'description',
      'key',
      'revision',
      'updated_at',
      'updated_by',
      'value',
    ],
  );
  return LegalVariable(
    description: json['description'] as String,
    key: json['key'] as String,
    revision: LegalVariable._read_revision(json['revision']),
    updatedAt: LegalVariable._read_updatedAt(json['updated_at']),
    updatedBy: json['updated_by'] as String?,
    value: json['value'] as String,
  );
}

Map<String, dynamic> _$LegalVariableToJson(LegalVariable instance) =>
    <String, dynamic>{
      'description': instance.description,
      'key': instance.key,
      'revision': ?LegalVariable._write_revision(instance.revision),
      'updated_at': ?LegalVariable._write_updatedAt(instance.updatedAt),
      'updated_by': ?instance.updatedBy,
      'value': instance.value,
    };
