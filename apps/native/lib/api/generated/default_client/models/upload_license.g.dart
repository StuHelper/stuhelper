// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'upload_license.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UploadLicense _$UploadLicenseFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'digest',
      'effective_date',
      'path',
      'reread_version',
      'slug',
      'version',
    ],
    requiredKeys: const ['digest', 'effective_date', 'path', 'slug', 'version'],
    disallowNullValues: const [
      'digest',
      'effective_date',
      'path',
      'reread_version',
      'slug',
      'version',
    ],
  );
  return UploadLicense(
    digest: json['digest'] as String,
    effectiveDate: json['effective_date'] as String,
    path: json['path'] as String,
    rereadVersion: json['reread_version'] as String?,
    slug: json['slug'] as String,
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$UploadLicenseToJson(UploadLicense instance) =>
    <String, dynamic>{
      'digest': instance.digest,
      'effective_date': instance.effectiveDate,
      'path': instance.path,
      'reread_version': ?instance.rereadVersion,
      'slug': instance.slug,
      'version': instance.version,
    };
