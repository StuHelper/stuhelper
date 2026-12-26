// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_legal_version_header.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminLegalVersionHeader _$AdminLegalVersionHeaderFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'changed_variables',
      'created_at',
      'effective_date',
      'id',
      'publication_digest',
      'published_at',
      'require_reread',
      'revision',
      'slug',
      'status',
      'updated_at',
      'version',
    ],
    requiredKeys: const [
      'created_at',
      'id',
      'require_reread',
      'revision',
      'slug',
      'status',
      'updated_at',
      'version',
    ],
    disallowNullValues: const [
      'created_at',
      'effective_date',
      'id',
      'publication_digest',
      'published_at',
      'require_reread',
      'revision',
      'slug',
      'status',
      'updated_at',
      'version',
    ],
  );
  return AdminLegalVersionHeader(
    changedVariables: (json['changed_variables'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    createdAt: AdminLegalVersionHeader._read_createdAt(json['created_at']),
    effectiveDate: json['effective_date'] as String?,
    id: json['id'] as String,
    publicationDigest: json['publication_digest'] as String?,
    publishedAt: AdminLegalVersionHeader._read_publishedAt(
      json['published_at'],
    ),
    requireReread: json['require_reread'] as bool,
    revision: AdminLegalVersionHeader._read_revision(json['revision']),
    slug: json['slug'] as String,
    status: AdminLegalVersionHeader._read_status(json['status']),
    updatedAt: AdminLegalVersionHeader._read_updatedAt(json['updated_at']),
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$AdminLegalVersionHeaderToJson(
  AdminLegalVersionHeader instance,
) => <String, dynamic>{
  'changed_variables': ?instance.changedVariables,
  'created_at': ?AdminLegalVersionHeader._write_createdAt(instance.createdAt),
  'effective_date': ?instance.effectiveDate,
  'id': instance.id,
  'publication_digest': ?instance.publicationDigest,
  'published_at': ?AdminLegalVersionHeader._write_publishedAt(
    instance.publishedAt,
  ),
  'require_reread': instance.requireReread,
  'revision': ?AdminLegalVersionHeader._write_revision(instance.revision),
  'slug': instance.slug,
  'status': ?AdminLegalVersionHeader._write_status(instance.status),
  'updated_at': ?AdminLegalVersionHeader._write_updatedAt(instance.updatedAt),
  'version': instance.version,
};
