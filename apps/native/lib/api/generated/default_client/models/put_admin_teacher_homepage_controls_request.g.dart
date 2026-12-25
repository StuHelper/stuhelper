// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'put_admin_teacher_homepage_controls_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PutAdminTeacherHomepageControlsRequest
_$PutAdminTeacherHomepageControlsRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'expected_revision',
      'independent',
      'override_photo_asset_id',
      'page_visibility',
      'reason',
      'rules',
    ],
    requiredKeys: const ['expected_revision', 'page_visibility', 'rules'],
    disallowNullValues: const [
      'expected_revision',
      'independent',
      'override_photo_asset_id',
      'page_visibility',
      'reason',
      'rules',
    ],
  );
  return PutAdminTeacherHomepageControlsRequest(
    expectedRevision:
        PutAdminTeacherHomepageControlsRequest._read_expectedRevision(
          json['expected_revision'],
        ),
    independent: json['independent'] as bool?,
    overridePhotoAssetId: json['override_photo_asset_id'] as String?,
    pageVisibility: PutAdminTeacherHomepageControlsRequest._read_pageVisibility(
      json['page_visibility'],
    ),
    reason: json['reason'] as String?,
    rules: (json['rules'] as List<dynamic>)
        .map((e) => HomepageFieldRule.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$PutAdminTeacherHomepageControlsRequestToJson(
  PutAdminTeacherHomepageControlsRequest instance,
) => <String, dynamic>{
  'expected_revision':
      ?PutAdminTeacherHomepageControlsRequest._write_expectedRevision(
        instance.expectedRevision,
      ),
  'independent': ?instance.independent,
  'override_photo_asset_id': ?instance.overridePhotoAssetId,
  'page_visibility':
      ?PutAdminTeacherHomepageControlsRequest._write_pageVisibility(
        instance.pageVisibility,
      ),
  'reason': ?instance.reason,
  'rules': instance.rules.map((e) => e.toJson()).toList(),
};
