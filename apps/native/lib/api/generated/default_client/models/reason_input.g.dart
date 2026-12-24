// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'reason_input.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReasonInput _$ReasonInputFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['reason'],
    disallowNullValues: const ['reason'],
  );
  return ReasonInput(reason: json['reason'] as String?);
}

Map<String, dynamic> _$ReasonInputToJson(ReasonInput instance) =>
    <String, dynamic>{'reason': ?instance.reason};
