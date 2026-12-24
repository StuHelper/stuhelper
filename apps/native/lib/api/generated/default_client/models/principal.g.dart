// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'principal.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Principal _$PrincipalFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'closure_effective_at',
      'consent_required',
      'display_name',
      'grants',
      'id',
      'is_super_admin',
      'permissions',
      'username',
    ],
    requiredKeys: const [
      'closure_effective_at',
      'consent_required',
      'display_name',
      'grants',
      'id',
      'is_super_admin',
      'permissions',
      'username',
    ],
    disallowNullValues: const [
      'consent_required',
      'display_name',
      'grants',
      'id',
      'is_super_admin',
      'permissions',
      'username',
    ],
  );
  return Principal(
    closureEffectiveAt: Principal._read_closureEffectiveAt(
      json['closure_effective_at'],
    ),
    consentRequired: json['consent_required'] as bool,
    displayName: json['display_name'] as String,
    grants: (json['grants'] as List<dynamic>)
        .map((e) => Grant.fromJson(e as Map<String, dynamic>))
        .toList(),
    id: json['id'] as String,
    isSuperAdmin: json['is_super_admin'] as bool,
    permissions: (json['permissions'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$PrincipalToJson(Principal instance) => <String, dynamic>{
  'closure_effective_at': Principal._write_closureEffectiveAt(
    instance.closureEffectiveAt,
  ),
  'consent_required': instance.consentRequired,
  'display_name': instance.displayName,
  'grants': instance.grants.map((e) => e.toJson()).toList(),
  'id': instance.id,
  'is_super_admin': instance.isSuperAdmin,
  'permissions': instance.permissions,
  'username': instance.username,
};
