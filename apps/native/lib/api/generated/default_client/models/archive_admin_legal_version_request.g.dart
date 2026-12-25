// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'archive_admin_legal_version_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ArchiveAdminLegalVersionRequest _$ArchiveAdminLegalVersionRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'reason'],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const ['expected_revision', 'reason'],
  );
  return ArchiveAdminLegalVersionRequest(
    expectedRevision: ArchiveAdminLegalVersionRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$ArchiveAdminLegalVersionRequestToJson(
  ArchiveAdminLegalVersionRequest instance,
) => <String, dynamic>{
  'expected_revision': ?ArchiveAdminLegalVersionRequest._write_expectedRevision(
    instance.expectedRevision,
  ),
  'reason': ?instance.reason,
};
