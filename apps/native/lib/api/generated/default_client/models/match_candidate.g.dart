// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'match_candidate.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MatchCandidate _$MatchCandidateFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['department', 'id', 'name', 'short_code', 'title'],
    requiredKeys: const ['id', 'name', 'short_code'],
    disallowNullValues: const [
      'department',
      'id',
      'name',
      'short_code',
      'title',
    ],
  );
  return MatchCandidate(
    department: json['department'] as String?,
    id: json['id'] as String,
    name: json['name'] as String,
    shortCode: json['short_code'] as String,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$MatchCandidateToJson(MatchCandidate instance) =>
    <String, dynamic>{
      'department': ?instance.department,
      'id': instance.id,
      'name': instance.name,
      'short_code': instance.shortCode,
      'title': ?instance.title,
    };
