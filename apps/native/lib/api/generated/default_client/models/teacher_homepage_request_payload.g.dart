// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_request_payload.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageRequestPayload _$TeacherHomepageRequestPayloadFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['has_photo', 'kind', 'note', 'rules'],
    requiredKeys: const ['kind'],
    disallowNullValues: const ['has_photo', 'kind', 'note'],
  );
  return TeacherHomepageRequestPayload(
    hasPhoto: json['has_photo'] as bool?,
    kind: TeacherHomepageRequestPayload._read_kind(json['kind']),
    note: json['note'] as String?,
    rules: (json['rules'] as List<dynamic>?)
        ?.map((e) => HomepageFieldRule.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$TeacherHomepageRequestPayloadToJson(
  TeacherHomepageRequestPayload instance,
) => <String, dynamic>{
  'has_photo': ?instance.hasPhoto,
  'kind': ?TeacherHomepageRequestPayload._write_kind(instance.kind),
  'note': ?instance.note,
  'rules': ?instance.rules?.map((e) => e.toJson()).toList(),
};
