// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wechat_bind_code.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WechatBindCode _$WechatBindCodeFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['bind_code', 'expires_in'],
    requiredKeys: const ['bind_code', 'expires_in'],
    disallowNullValues: const ['bind_code', 'expires_in'],
  );
  return WechatBindCode(
    bindCode: json['bind_code'] as String,
    expiresIn: WechatBindCode._read_expiresIn(json['expires_in']),
  );
}

Map<String, dynamic> _$WechatBindCodeToJson(WechatBindCode instance) =>
    <String, dynamic>{
      'bind_code': instance.bindCode,
      'expires_in': ?WechatBindCode._write_expiresIn(instance.expiresIn),
    };
