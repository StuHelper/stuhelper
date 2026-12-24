// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'grant.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Grant _$GrantFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['campus', 'group_id', 'module', 'permission', 'school'],
    requiredKeys: const ['permission'],
    disallowNullValues: const [
      'campus',
      'group_id',
      'module',
      'permission',
      'school',
    ],
  );
  return Grant(
    campus: Grant._presentValue(json, 'campus') == null
        ? "*"
        : Grant._read_campus(Grant._presentValue(json, 'campus') as Object),
    groupId: Grant._presentValue(json, 'group_id') == null
        ? "*"
        : Grant._read_groupId(Grant._presentValue(json, 'group_id') as Object),
    module: Grant._presentValue(json, 'module') == null
        ? "*"
        : Grant._read_module(Grant._presentValue(json, 'module') as Object),
    permission: json['permission'] as String,
    school: Grant._presentValue(json, 'school') == null
        ? "*"
        : Grant._read_school(Grant._presentValue(json, 'school') as Object),
  );
}

Map<String, dynamic> _$GrantToJson(Grant instance) => <String, dynamic>{
  'campus': ?Grant._write_campus(instance.campus),
  'group_id': ?Grant._write_groupId(instance.groupId),
  'module': ?Grant._write_module(instance.module),
  'permission': instance.permission,
  'school': ?Grant._write_school(instance.school),
};
