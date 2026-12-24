// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_upload_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateUploadBody _$CreateUploadBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'declared_size',
      'expected_sha256',
      'filename',
      'purpose',
      'reuse_existing',
    ],
    requiredKeys: const ['declared_size', 'filename', 'purpose'],
    disallowNullValues: const [
      'declared_size',
      'expected_sha256',
      'filename',
      'purpose',
      'reuse_existing',
    ],
  );
  return CreateUploadBody(
    declaredSize: CreateUploadBody._read_declaredSize(json['declared_size']),
    expectedSha256: json['expected_sha256'] as String?,
    filename: json['filename'] as String,
    purpose: CreateUploadBody._read_purpose(json['purpose']),
    reuseExisting: json['reuse_existing'] as bool?,
  );
}

Map<String, dynamic> _$CreateUploadBodyToJson(
  CreateUploadBody instance,
) => <String, dynamic>{
  'declared_size': ?CreateUploadBody._write_declaredSize(instance.declaredSize),
  'expected_sha256': ?instance.expectedSha256,
  'filename': instance.filename,
  'purpose': ?CreateUploadBody._write_purpose(instance.purpose),
  'reuse_existing': ?instance.reuseExisting,
};
