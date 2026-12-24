// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'binding_view.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

BindingView _$BindingViewFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'can_revoke',
      'display_name',
      'group_id',
      'id',
      'module',
      'role_code',
      'role_id',
      'school',
      'user_id',
      'username',
    ],
    requiredKeys: const [
      'campus',
      'can_revoke',
      'display_name',
      'group_id',
      'id',
      'module',
      'role_code',
      'role_id',
      'school',
      'user_id',
      'username',
    ],
    disallowNullValues: const [
      'campus',
      'can_revoke',
      'display_name',
      'group_id',
      'id',
      'module',
      'role_code',
      'role_id',
      'school',
      'user_id',
      'username',
    ],
  );
  return BindingView(
    campus: json['campus'] as String,
    canRevoke: json['can_revoke'] as bool,
    displayName: json['display_name'] as String,
    groupId: json['group_id'] as String,
    id: json['id'] as String,
    module: json['module'] as String,
    roleCode: json['role_code'] as String,
    roleId: json['role_id'] as String,
    school: json['school'] as String,
    userId: json['user_id'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$BindingViewToJson(BindingView instance) =>
    <String, dynamic>{
      'campus': instance.campus,
      'can_revoke': instance.canRevoke,
      'display_name': instance.displayName,
      'group_id': instance.groupId,
      'id': instance.id,
      'module': instance.module,
      'role_code': instance.roleCode,
      'role_id': instance.roleId,
      'school': instance.school,
      'user_id': instance.userId,
      'username': instance.username,
    };
