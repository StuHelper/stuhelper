// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_member_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateMemberBody _$UpdateMemberBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['action'],
    requiredKeys: const ['action'],
    disallowNullValues: const ['action'],
  );
  return UpdateMemberBody(
    action: UpdateMemberBody._read_action(json['action']),
  );
}

Map<String, dynamic> _$UpdateMemberBodyToJson(UpdateMemberBody instance) =>
    <String, dynamic>{
      'action': ?UpdateMemberBody._write_action(instance.action),
    };
