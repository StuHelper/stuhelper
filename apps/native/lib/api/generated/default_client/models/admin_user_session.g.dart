// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_user_session.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminUserSession _$AdminUserSessionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'auth_kind',
      'client_kind',
      'created_at',
      'device_label',
      'expires_at',
      'id',
    ],
    requiredKeys: const [
      'auth_kind',
      'client_kind',
      'created_at',
      'device_label',
      'expires_at',
      'id',
    ],
    disallowNullValues: const [
      'auth_kind',
      'client_kind',
      'created_at',
      'device_label',
      'expires_at',
      'id',
    ],
  );
  return AdminUserSession(
    authKind: AdminUserSession._read_authKind(json['auth_kind']),
    clientKind: AdminUserSession._read_clientKind(json['client_kind']),
    createdAt: AdminUserSession._read_createdAt(json['created_at']),
    deviceLabel: json['device_label'] as String,
    expiresAt: AdminUserSession._read_expiresAt(json['expires_at']),
    id: json['id'] as String,
  );
}

Map<String, dynamic> _$AdminUserSessionToJson(AdminUserSession instance) =>
    <String, dynamic>{
      'auth_kind': ?AdminUserSession._write_authKind(instance.authKind),
      'client_kind': ?AdminUserSession._write_clientKind(instance.clientKind),
      'created_at': ?AdminUserSession._write_createdAt(instance.createdAt),
      'device_label': instance.deviceLabel,
      'expires_at': ?AdminUserSession._write_expiresAt(instance.expiresAt),
      'id': instance.id,
    };
