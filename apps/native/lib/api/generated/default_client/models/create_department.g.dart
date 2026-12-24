// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_department.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateDepartment _$CreateDepartmentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['code', 'name', 'reason', 'status'],
    requiredKeys: const ['name'],
    disallowNullValues: const ['code', 'name', 'reason', 'status'],
  );
  return CreateDepartment(
    code: json['code'] as String?,
    name: json['name'] as String,
    reason: json['reason'] as String?,
    status: CreateDepartment._presentValue(json, 'status') == null
        ? CreateDepartmentStatus.active
        : CreateDepartment._read_status(
            CreateDepartment._presentValue(json, 'status') as Object,
          ),
  );
}

Map<String, dynamic> _$CreateDepartmentToJson(CreateDepartment instance) =>
    <String, dynamic>{
      'code': ?instance.code,
      'name': instance.name,
      'reason': ?instance.reason,
      'status': ?CreateDepartment._write_status(instance.status),
    };
