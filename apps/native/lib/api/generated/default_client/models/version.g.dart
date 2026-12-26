// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'version.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Version _$VersionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'access',
      'attributes',
      'category_id',
      'decision_reason',
      'description',
      'files',
      'id',
      'origin_author',
      'origin_kind',
      'origin_license',
      'origin_source',
      'state',
      'tags',
      'title',
      'upload_license_digest',
      'upload_license_version',
      'version_no',
    ],
    requiredKeys: const [
      'access',
      'category_id',
      'files',
      'id',
      'origin_kind',
      'state',
      'title',
      'version_no',
    ],
    disallowNullValues: const [
      'access',
      'attributes',
      'category_id',
      'decision_reason',
      'description',
      'files',
      'id',
      'origin_author',
      'origin_kind',
      'origin_license',
      'origin_source',
      'state',
      'title',
      'upload_license_digest',
      'upload_license_version',
      'version_no',
    ],
  );
  return Version(
    access: Version._read_access(json['access']),
    attributes: json['attributes'] as Map<String, dynamic>?,
    categoryId: json['category_id'] as String,
    decisionReason: json['decision_reason'] as String?,
    description: json['description'] as String?,
    files: (json['files'] as List<dynamic>)
        .map((e) => ResourceFile.fromJson(e as Map<String, dynamic>))
        .toList(),
    id: json['id'] as String,
    originAuthor: json['origin_author'] as String?,
    originKind: Version._read_originKind(json['origin_kind']),
    originLicense: json['origin_license'] as String?,
    originSource: json['origin_source'] as String?,
    state: json['state'] as String,
    tags: (json['tags'] as List<dynamic>?)?.map((e) => e as String).toList(),
    title: json['title'] as String,
    uploadLicenseDigest: json['upload_license_digest'] as String?,
    uploadLicenseVersion: json['upload_license_version'] as String?,
    versionNo: Version._read_versionNo(json['version_no']),
  );
}

Map<String, dynamic> _$VersionToJson(Version instance) => <String, dynamic>{
  'access': ?Version._write_access(instance.access),
  'attributes': ?instance.attributes,
  'category_id': instance.categoryId,
  'decision_reason': ?instance.decisionReason,
  'description': ?instance.description,
  'files': instance.files.map((e) => e.toJson()).toList(),
  'id': instance.id,
  'origin_author': ?instance.originAuthor,
  'origin_kind': ?Version._write_originKind(instance.originKind),
  'origin_license': ?instance.originLicense,
  'origin_source': ?instance.originSource,
  'state': instance.state,
  'tags': ?instance.tags,
  'title': instance.title,
  'upload_license_digest': ?instance.uploadLicenseDigest,
  'upload_license_version': ?instance.uploadLicenseVersion,
  'version_no': ?Version._write_versionNo(instance.versionNo),
};
