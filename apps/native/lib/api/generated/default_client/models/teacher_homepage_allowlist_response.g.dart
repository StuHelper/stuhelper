// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_allowlist_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageAllowlistResponse _$TeacherHomepageAllowlistResponseFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'allowed_domains',
      'allowed_fields',
      'excluded_photo_sha256s',
      'fields_customized',
      'revision',
      'school_id',
      'updated_at',
    ],
    requiredKeys: const [
      'allowed_domains',
      'allowed_fields',
      'excluded_photo_sha256s',
      'fields_customized',
      'revision',
      'school_id',
    ],
    disallowNullValues: const [
      'allowed_domains',
      'allowed_fields',
      'excluded_photo_sha256s',
      'fields_customized',
      'revision',
      'school_id',
      'updated_at',
    ],
  );
  return TeacherHomepageAllowlistResponse(
    allowedDomains: (json['allowed_domains'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    allowedFields: (json['allowed_fields'] as List<dynamic>)
        .map((e) => HomepageFieldSelector.fromJson(e as Map<String, dynamic>))
        .toList(),
    excludedPhotoSha256s: (json['excluded_photo_sha256s'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    fieldsCustomized: json['fields_customized'] as bool,
    revision: TeacherHomepageAllowlistResponse._read_revision(json['revision']),
    schoolId: json['school_id'] as String,
    updatedAt: TeacherHomepageAllowlistResponse._read_updatedAt(
      json['updated_at'],
    ),
  );
}

Map<String, dynamic> _$TeacherHomepageAllowlistResponseToJson(
  TeacherHomepageAllowlistResponse instance,
) => <String, dynamic>{
  'allowed_domains': instance.allowedDomains,
  'allowed_fields': instance.allowedFields.map((e) => e.toJson()).toList(),
  'excluded_photo_sha256s': instance.excludedPhotoSha256s,
  'fields_customized': instance.fieldsCustomized,
  'revision': ?TeacherHomepageAllowlistResponse._write_revision(
    instance.revision,
  ),
  'school_id': instance.schoolId,
  'updated_at': ?TeacherHomepageAllowlistResponse._write_updatedAt(
    instance.updatedAt,
  ),
};
