// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'exchange_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ExchangeInputBody _$ExchangeInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'client_kind',
      'code',
      'code_verifier',
      'device_label',
      'redirect_uri',
    ],
    requiredKeys: const [
      'client_kind',
      'code',
      'code_verifier',
      'redirect_uri',
    ],
    disallowNullValues: const [
      'client_kind',
      'code',
      'code_verifier',
      'device_label',
      'redirect_uri',
    ],
  );
  return ExchangeInputBody(
    clientKind: ExchangeInputBody._read_clientKind(json['client_kind']),
    code: json['code'] as String,
    codeVerifier: json['code_verifier'] as String,
    deviceLabel: json['device_label'] as String?,
    redirectUri: json['redirect_uri'] as String,
  );
}

Map<String, dynamic> _$ExchangeInputBodyToJson(ExchangeInputBody instance) =>
    <String, dynamic>{
      'client_kind': ?ExchangeInputBody._write_clientKind(instance.clientKind),
      'code': instance.code,
      'code_verifier': instance.codeVerifier,
      'device_label': ?instance.deviceLabel,
      'redirect_uri': instance.redirectUri,
    };
