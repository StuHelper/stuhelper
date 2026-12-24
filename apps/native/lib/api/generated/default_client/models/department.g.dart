// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'department.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Department _$DepartmentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'code',
      'created_at',
      'id',
      'name',
      'revision',
      'status',
      'updated_at',
    ],
    requiredKeys: const [
      'code',
      'created_at',
      'id',
      'name',
      'revision',
      'status',
      'updated_at',
    ],
    disallowNullValues: const [
      'code',
      'created_at',
      'id',
      'name',
      'revision',
      'status',
      'updated_at',
    ],
  );
  return Department(
    code: json['code'] as String,
    createdAt: Department._read_createdAt(json['created_at']),
    id: json['id'] as String,
    name: json['name'] as String,
    revision: Department._read_revision(json['revision']),
    status: json['status'] as String,
    updatedAt: Department._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$DepartmentToJson(Department instance) =>
    <String, dynamic>{
      'code': instance.code,
      'created_at': ?Department._write_createdAt(instance.createdAt),
      'id': instance.id,
      'name': instance.name,
      'revision': ?Department._write_revision(instance.revision),
      'status': instance.status,
      'updated_at': ?Department._write_updatedAt(instance.updatedAt),
    };
