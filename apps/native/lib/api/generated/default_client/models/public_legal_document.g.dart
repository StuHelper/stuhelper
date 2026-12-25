// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'public_legal_document.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PublicLegalDocument _$PublicLegalDocumentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'digest',
      'effective_date',
      'fallback',
      'html',
      'kind',
      'locale',
      'published_at',
      'requires_consent',
      'requires_reading',
      'slug',
      'status',
      'title',
      'version',
    ],
    requiredKeys: const [
      'digest',
      'effective_date',
      'fallback',
      'html',
      'kind',
      'locale',
      'requires_consent',
      'requires_reading',
      'slug',
      'status',
      'title',
      'version',
    ],
    disallowNullValues: const [
      'digest',
      'effective_date',
      'fallback',
      'html',
      'kind',
      'locale',
      'published_at',
      'requires_consent',
      'requires_reading',
      'slug',
      'status',
      'title',
      'version',
    ],
  );
  return PublicLegalDocument(
    digest: json['digest'] as String,
    effectiveDate: json['effective_date'] as String,
    fallback: json['fallback'] as bool,
    html: json['html'] as String,
    kind: PublicLegalDocument._read_kind(json['kind']),
    locale: json['locale'] as String,
    publishedAt: PublicLegalDocument._read_publishedAt(json['published_at']),
    requiresConsent: json['requires_consent'] as bool,
    requiresReading: json['requires_reading'] as bool,
    slug: json['slug'] as String,
    status: PublicLegalDocument._read_status(json['status']),
    title: json['title'] as String,
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$PublicLegalDocumentToJson(
  PublicLegalDocument instance,
) => <String, dynamic>{
  'digest': instance.digest,
  'effective_date': instance.effectiveDate,
  'fallback': instance.fallback,
  'html': instance.html,
  'kind': ?PublicLegalDocument._write_kind(instance.kind),
  'locale': instance.locale,
  'published_at': ?PublicLegalDocument._write_publishedAt(instance.publishedAt),
  'requires_consent': instance.requiresConsent,
  'requires_reading': instance.requiresReading,
  'slug': instance.slug,
  'status': ?PublicLegalDocument._write_status(instance.status),
  'title': instance.title,
  'version': instance.version,
};
