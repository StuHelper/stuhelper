// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'patch_campus_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PatchCampusInputBody _$PatchCampusInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['name', 'reason', 'revision', 'short_name', 'status'],
    requiredKeys: const ['revision'],
    disallowNullValues: const [
      'name',
      'reason',
      'revision',
      'short_name',
      'status',
    ],
  );
  return PatchCampusInputBody(
    name: json['name'] as String?,
    reason: json['reason'] as String?,
    revision: PatchCampusInputBody._read_revision(json['revision']),
    shortName: json['short_name'] as String?,
    status: PatchCampusInputBody._read_status(json['status']),
  );
}

Map<String, dynamic> _$PatchCampusInputBodyToJson(
  PatchCampusInputBody instance,
) => <String, dynamic>{
  'name': ?instance.name,
  'reason': ?instance.reason,
  'revision': ?PatchCampusInputBody._write_revision(instance.revision),
  'short_name': ?instance.shortName,
  'status': ?PatchCampusInputBody._write_status(instance.status),
};
