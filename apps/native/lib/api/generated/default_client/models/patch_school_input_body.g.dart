// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'patch_school_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PatchSchoolInputBody _$PatchSchoolInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'code',
      'description',
      'english_name',
      'name',
      'reason',
      'revision',
      'short_name',
      'status',
    ],
    requiredKeys: const ['revision'],
    disallowNullValues: const [
      'code',
      'description',
      'english_name',
      'name',
      'reason',
      'revision',
      'short_name',
      'status',
    ],
  );
  return PatchSchoolInputBody(
    code: json['code'] as String?,
    description: json['description'] as String?,
    englishName: json['english_name'] as String?,
    name: json['name'] as String?,
    reason: json['reason'] as String?,
    revision: PatchSchoolInputBody._read_revision(json['revision']),
    shortName: json['short_name'] as String?,
    status: PatchSchoolInputBody._read_status(json['status']),
  );
}

Map<String, dynamic> _$PatchSchoolInputBodyToJson(
  PatchSchoolInputBody instance,
) => <String, dynamic>{
  'code': ?instance.code,
  'description': ?instance.description,
  'english_name': ?instance.englishName,
  'name': ?instance.name,
  'reason': ?instance.reason,
  'revision': ?PatchSchoolInputBody._write_revision(instance.revision),
  'short_name': ?instance.shortName,
  'status': ?PatchSchoolInputBody._write_status(instance.status),
};
