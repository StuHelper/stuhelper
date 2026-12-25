// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'put_admin_teacher_homepage_allowlist_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PutAdminTeacherHomepageAllowlistRequest
_$PutAdminTeacherHomepageAllowlistRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'allowed_domains',
      'allowed_fields',
      'excluded_photo_sha256s',
      'expected_revision',
      'fields_customized',
      'reason',
    ],
    requiredKeys: const [
      'allowed_domains',
      'excluded_photo_sha256s',
      'expected_revision',
    ],
    disallowNullValues: const [
      'allowed_domains',
      'excluded_photo_sha256s',
      'expected_revision',
      'fields_customized',
      'reason',
    ],
  );
  return PutAdminTeacherHomepageAllowlistRequest(
    allowedDomains: (json['allowed_domains'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    allowedFields: (json['allowed_fields'] as List<dynamic>?)
        ?.map((e) => HomepageFieldSelector.fromJson(e as Map<String, dynamic>))
        .toList(),
    excludedPhotoSha256s: (json['excluded_photo_sha256s'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    expectedRevision:
        PutAdminTeacherHomepageAllowlistRequest._read_expectedRevision(
          json['expected_revision'],
        ),
    fieldsCustomized: json['fields_customized'] as bool?,
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$PutAdminTeacherHomepageAllowlistRequestToJson(
  PutAdminTeacherHomepageAllowlistRequest instance,
) => <String, dynamic>{
  'allowed_domains': instance.allowedDomains,
  'allowed_fields': ?instance.allowedFields?.map((e) => e.toJson()).toList(),
  'excluded_photo_sha256s': instance.excludedPhotoSha256s,
  'expected_revision':
      ?PutAdminTeacherHomepageAllowlistRequest._write_expectedRevision(
        instance.expectedRevision,
      ),
  'fields_customized': ?instance.fieldsCustomized,
  'reason': ?instance.reason,
};
