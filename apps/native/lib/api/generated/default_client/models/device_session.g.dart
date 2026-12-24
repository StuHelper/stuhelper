// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'device_session.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeviceSession _$DeviceSessionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'auth_kind',
      'client_kind',
      'created_at',
      'current',
      'device_label',
      'expires_at',
      'id',
    ],
    requiredKeys: const [
      'auth_kind',
      'client_kind',
      'created_at',
      'current',
      'device_label',
      'expires_at',
      'id',
    ],
    disallowNullValues: const [
      'auth_kind',
      'client_kind',
      'created_at',
      'current',
      'device_label',
      'expires_at',
      'id',
    ],
  );
  return DeviceSession(
    authKind: DeviceSession._read_authKind(json['auth_kind']),
    clientKind: DeviceSession._read_clientKind(json['client_kind']),
    createdAt: DeviceSession._read_createdAt(json['created_at']),
    current: json['current'] as bool,
    deviceLabel: json['device_label'] as String,
    expiresAt: DeviceSession._read_expiresAt(json['expires_at']),
    id: json['id'] as String,
  );
}

Map<String, dynamic> _$DeviceSessionToJson(DeviceSession instance) =>
    <String, dynamic>{
      'auth_kind': ?DeviceSession._write_authKind(instance.authKind),
      'client_kind': ?DeviceSession._write_clientKind(instance.clientKind),
      'created_at': ?DeviceSession._write_createdAt(instance.createdAt),
      'current': instance.current,
      'device_label': instance.deviceLabel,
      'expires_at': ?DeviceSession._write_expiresAt(instance.expiresAt),
      'id': instance.id,
    };
