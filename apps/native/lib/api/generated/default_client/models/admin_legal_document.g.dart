// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_legal_document.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminLegalDocument _$AdminLegalDocumentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'kind',
      'requires_consent',
      'requires_reading',
      'slug',
      'versions',
    ],
    requiredKeys: const [
      'kind',
      'requires_consent',
      'requires_reading',
      'slug',
      'versions',
    ],
    disallowNullValues: const [
      'kind',
      'requires_consent',
      'requires_reading',
      'slug',
      'versions',
    ],
  );
  return AdminLegalDocument(
    kind: AdminLegalDocument._read_kind(json['kind']),
    requiresConsent: json['requires_consent'] as bool,
    requiresReading: json['requires_reading'] as bool,
    slug: json['slug'] as String,
    versions: (json['versions'] as List<dynamic>)
        .map((e) => AdminLegalVersionHeader.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$AdminLegalDocumentToJson(AdminLegalDocument instance) =>
    <String, dynamic>{
      'kind': ?AdminLegalDocument._write_kind(instance.kind),
      'requires_consent': instance.requiresConsent,
      'requires_reading': instance.requiresReading,
      'slug': instance.slug,
      'versions': instance.versions.map((e) => e.toJson()).toList(),
    };
