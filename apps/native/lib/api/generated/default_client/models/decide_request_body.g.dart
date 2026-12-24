// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'decide_request_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DecideRequestBody _$DecideRequestBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['decision', 'note'],
    requiredKeys: const ['decision'],
    disallowNullValues: const ['decision', 'note'],
  );
  return DecideRequestBody(
    decision: DecideRequestBody._read_decision(json['decision']),
    note: json['note'] as String?,
  );
}

Map<String, dynamic> _$DecideRequestBodyToJson(DecideRequestBody instance) =>
    <String, dynamic>{
      'decision': ?DecideRequestBody._write_decision(instance.decision),
      'note': ?instance.note,
    };
