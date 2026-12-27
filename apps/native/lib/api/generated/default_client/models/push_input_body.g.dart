// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'push_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PushInputBody _$PushInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['registration_token'],
    requiredKeys: const ['registration_token'],
    disallowNullValues: const ['registration_token'],
  );
  return PushInputBody(registrationToken: json['registration_token'] as String);
}

Map<String, dynamic> _$PushInputBodyToJson(PushInputBody instance) =>
    <String, dynamic>{'registration_token': instance.registrationToken};
