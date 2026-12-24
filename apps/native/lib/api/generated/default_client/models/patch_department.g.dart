// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'patch_department.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PatchDepartment _$PatchDepartmentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['code', 'name', 'reason', 'revision', 'status'],
    requiredKeys: const ['revision'],
    disallowNullValues: const ['code', 'name', 'reason', 'revision', 'status'],
  );
  return PatchDepartment(
    code: json['code'] as String?,
    name: json['name'] as String?,
    reason: json['reason'] as String?,
    revision: PatchDepartment._read_revision(json['revision']),
    status: PatchDepartment._read_status(json['status']),
  );
}

Map<String, dynamic> _$PatchDepartmentToJson(PatchDepartment instance) =>
    <String, dynamic>{
      'code': ?instance.code,
      'name': ?instance.name,
      'reason': ?instance.reason,
      'revision': ?PatchDepartment._write_revision(instance.revision),
      'status': ?PatchDepartment._write_status(instance.status),
    };
