// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'mutual_aid.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MutualAid _$MutualAidFromJson(Map<String, dynamic> json) {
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
  return MutualAid(
    contactHint: json['contact_hint'] as String?,
    location: json['location'] as String?,
    status: MutualAid._read_status(json['status']),
    timeHint: json['time_hint'] as String?,
  );
}

Map<String, dynamic> _$MutualAidToJson(MutualAid instance) => <String, dynamic>{
  'contact_hint': ?instance.contactHint,
  'location': ?instance.location,
  'status': ?MutualAid._write_status(instance.status),
  'time_hint': ?instance.timeHint,
};
