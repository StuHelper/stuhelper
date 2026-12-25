// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'public_legal_version_summary.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PublicLegalVersionSummary _$PublicLegalVersionSummaryFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'digest',
      'effective_date',
      'published_at',
      'require_reread',
      'status',
      'version',
    ],
    requiredKeys: const [
      'digest',
      'effective_date',
      'require_reread',
      'status',
      'version',
    ],
    disallowNullValues: const [
      'digest',
      'effective_date',
      'published_at',
      'require_reread',
      'status',
      'version',
    ],
  );
  return PublicLegalVersionSummary(
    digest: json['digest'] as String,
    effectiveDate: json['effective_date'] as String,
    publishedAt: PublicLegalVersionSummary._read_publishedAt(
      json['published_at'],
    ),
    requireReread: json['require_reread'] as bool,
    status: PublicLegalVersionSummary._read_status(json['status']),
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$PublicLegalVersionSummaryToJson(
  PublicLegalVersionSummary instance,
) => <String, dynamic>{
  'digest': instance.digest,
  'effective_date': instance.effectiveDate,
  'published_at': ?PublicLegalVersionSummary._write_publishedAt(
    instance.publishedAt,
  ),
  'require_reread': instance.requireReread,
  'status': ?PublicLegalVersionSummary._write_status(instance.status),
  'version': instance.version,
};
