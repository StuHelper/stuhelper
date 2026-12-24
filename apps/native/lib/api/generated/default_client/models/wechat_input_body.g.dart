// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wechat_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WechatInputBody _$WechatInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['bind_code', 'code', 'device_label'],
    requiredKeys: const ['code'],
    disallowNullValues: const ['bind_code', 'code', 'device_label'],
  );
  return WechatInputBody(
    bindCode: json['bind_code'] as String?,
    code: json['code'] as String,
    deviceLabel: json['device_label'] as String?,
  );
}

Map<String, dynamic> _$WechatInputBodyToJson(WechatInputBody instance) =>
    <String, dynamic>{
      'bind_code': ?instance.bindCode,
      'code': instance.code,
      'device_label': ?instance.deviceLabel,
    };
