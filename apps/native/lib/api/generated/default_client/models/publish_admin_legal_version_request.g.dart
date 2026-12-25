// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'publish_admin_legal_version_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PublishAdminLegalVersionRequest _$PublishAdminLegalVersionRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'effective_date',
      'expected_revision',
      'publication_digest',
      'reason',
    ],
    requiredKeys: const ['expected_revision', 'publication_digest'],
    disallowNullValues: const [
      'effective_date',
      'expected_revision',
      'publication_digest',
      'reason',
    ],
  );
  return PublishAdminLegalVersionRequest(
    effectiveDate: json['effective_date'] as String?,
    expectedRevision: PublishAdminLegalVersionRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    publicationDigest: json['publication_digest'] as String,
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$PublishAdminLegalVersionRequestToJson(
  PublishAdminLegalVersionRequest instance,
) => <String, dynamic>{
  'effective_date': ?instance.effectiveDate,
  'expected_revision': ?PublishAdminLegalVersionRequest._write_expectedRevision(
    instance.expectedRevision,
  ),
  'publication_digest': instance.publicationDigest,
  'reason': ?instance.reason,
};
