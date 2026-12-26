// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_legal_version_detail.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminLegalVersionDetail _$AdminLegalVersionDetailFromJson(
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
      'published_by',
      'require_reread',
      'revision',
      'slug',
      'status',
      'translations',
      'updated_at',
      'variable_snapshot',
      'version',
    ],
    requiredKeys: const [
      'created_at',
      'id',
      'require_reread',
      'revision',
      'slug',
      'status',
      'translations',
      'updated_at',
      'version',
    ],
    disallowNullValues: const [
      'created_at',
      'effective_date',
      'id',
      'publication_digest',
      'published_at',
      'published_by',
      'require_reread',
      'revision',
      'slug',
      'status',
      'translations',
      'updated_at',
      'variable_snapshot',
      'version',
    ],
  );
  return AdminLegalVersionDetail(
    changedVariables: (json['changed_variables'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    createdAt: AdminLegalVersionDetail._read_createdAt(json['created_at']),
    effectiveDate: json['effective_date'] as String?,
    id: json['id'] as String,
    publicationDigest: json['publication_digest'] as String?,
    publishedAt: AdminLegalVersionDetail._read_publishedAt(
      json['published_at'],
    ),
    publishedBy: json['published_by'] as String?,
    requireReread: json['require_reread'] as bool,
    revision: AdminLegalVersionDetail._read_revision(json['revision']),
    slug: json['slug'] as String,
    status: AdminLegalVersionDetail._read_status(json['status']),
    translations: (json['translations'] as Map<String, dynamic>).map(
      (k, e) => MapEntry(k, LocaleContent.fromJson(e as Map<String, dynamic>)),
    ),
    updatedAt: AdminLegalVersionDetail._read_updatedAt(json['updated_at']),
    variableSnapshot: (json['variable_snapshot'] as Map<String, dynamic>?)?.map(
      (k, e) => MapEntry(k, e as String),
    ),
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$AdminLegalVersionDetailToJson(
  AdminLegalVersionDetail instance,
) => <String, dynamic>{
  'changed_variables': ?instance.changedVariables,
  'created_at': ?AdminLegalVersionDetail._write_createdAt(instance.createdAt),
  'effective_date': ?instance.effectiveDate,
  'id': instance.id,
  'publication_digest': ?instance.publicationDigest,
  'published_at': ?AdminLegalVersionDetail._write_publishedAt(
    instance.publishedAt,
  ),
  'published_by': ?instance.publishedBy,
  'require_reread': instance.requireReread,
  'revision': ?AdminLegalVersionDetail._write_revision(instance.revision),
  'slug': instance.slug,
  'status': ?AdminLegalVersionDetail._write_status(instance.status),
  'translations': instance.translations.map((k, e) => MapEntry(k, e.toJson())),
  'updated_at': ?AdminLegalVersionDetail._write_updatedAt(instance.updatedAt),
  'variable_snapshot': ?instance.variableSnapshot,
  'version': instance.version,
};
