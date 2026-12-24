// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'binding_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

BindingInputBody _$BindingInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'group_id',
      'module',
      'reason',
      'role_id',
      'school',
      'username',
    ],
    requiredKeys: const ['role_id', 'username'],
    disallowNullValues: const [
      'campus',
      'group_id',
      'module',
      'reason',
      'role_id',
      'school',
      'username',
    ],
  );
  return BindingInputBody(
    campus: BindingInputBody._presentValue(json, 'campus') == null
        ? "*"
        : BindingInputBody._read_campus(
            BindingInputBody._presentValue(json, 'campus') as Object,
          ),
    groupId: BindingInputBody._presentValue(json, 'group_id') == null
        ? "*"
        : BindingInputBody._read_groupId(
            BindingInputBody._presentValue(json, 'group_id') as Object,
          ),
    module: BindingInputBody._presentValue(json, 'module') == null
        ? "*"
        : BindingInputBody._read_module(
            BindingInputBody._presentValue(json, 'module') as Object,
          ),
    reason: json['reason'] as String?,
    roleId: json['role_id'] as String,
    school: BindingInputBody._presentValue(json, 'school') == null
        ? "*"
        : BindingInputBody._read_school(
            BindingInputBody._presentValue(json, 'school') as Object,
          ),
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$BindingInputBodyToJson(BindingInputBody instance) =>
    <String, dynamic>{
      'campus': ?BindingInputBody._write_campus(instance.campus),
      'group_id': ?BindingInputBody._write_groupId(instance.groupId),
      'module': ?BindingInputBody._write_module(instance.module),
      'reason': ?instance.reason,
      'role_id': instance.roleId,
      'school': ?BindingInputBody._write_school(instance.school),
      'username': instance.username,
    };
