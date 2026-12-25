// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'submit_teacher_homepage_request_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SubmitTeacherHomepageRequestRequest
_$SubmitTeacherHomepageRequestRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['kind', 'note', 'photo_asset_id', 'reason', 'rules'],
    requiredKeys: const ['kind', 'reason'],
    disallowNullValues: const ['kind', 'note', 'photo_asset_id', 'reason'],
  );
  return SubmitTeacherHomepageRequestRequest(
    kind: SubmitTeacherHomepageRequestRequest._read_kind(json['kind']),
    note: json['note'] as String?,
    photoAssetId: json['photo_asset_id'] as String?,
    reason: json['reason'] as String,
    rules: (json['rules'] as List<dynamic>?)
        ?.map((e) => HomepageFieldRule.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$SubmitTeacherHomepageRequestRequestToJson(
  SubmitTeacherHomepageRequestRequest instance,
) => <String, dynamic>{
  'kind': ?SubmitTeacherHomepageRequestRequest._write_kind(instance.kind),
  'note': ?instance.note,
  'photo_asset_id': ?instance.photoAssetId,
  'reason': instance.reason,
  'rules': ?instance.rules?.map((e) => e.toJson()).toList(),
};
