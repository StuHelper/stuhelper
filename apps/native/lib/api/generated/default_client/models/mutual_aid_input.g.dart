// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'mutual_aid_input.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MutualAidInput _$MutualAidInputFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['contact_hint', 'location', 'status', 'time_hint'],
    disallowNullValues: const [
      'contact_hint',
      'location',
      'status',
      'time_hint',
    ],
  );
  return MutualAidInput(
    contactHint: json['contact_hint'] as String?,
    location: json['location'] as String?,
    status: MutualAidInput._read_status(json['status']),
    timeHint: json['time_hint'] as String?,
  );
}

Map<String, dynamic> _$MutualAidInputToJson(MutualAidInput instance) =>
    <String, dynamic>{
      'contact_hint': ?instance.contactHint,
      'location': ?instance.location,
      'status': ?MutualAidInput._write_status(instance.status),
      'time_hint': ?instance.timeHint,
    };
