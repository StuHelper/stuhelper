// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'legal_preview_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

LegalPreviewResult _$LegalPreviewResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'effective_date',
      'issues',
      'publication_digest',
      'ready_to_publish',
      'require_reread',
      'slug',
      'translations',
      'variable_snapshot',
      'version',
    ],
    requiredKeys: const [
      'issues',
      'publication_digest',
      'ready_to_publish',
      'require_reread',
      'slug',
      'translations',
      'variable_snapshot',
      'version',
    ],
    disallowNullValues: const [
      'effective_date',
      'issues',
      'publication_digest',
      'ready_to_publish',
      'require_reread',
      'slug',
      'translations',
      'variable_snapshot',
      'version',
    ],
  );
  return LegalPreviewResult(
    effectiveDate: json['effective_date'] as String?,
    issues: (json['issues'] as List<dynamic>)
        .map((e) => ValidationIssue.fromJson(e as Map<String, dynamic>))
        .toList(),
    publicationDigest: json['publication_digest'] as String,
    readyToPublish: json['ready_to_publish'] as bool,
    requireReread: json['require_reread'] as bool,
    slug: json['slug'] as String,
    translations: (json['translations'] as Map<String, dynamic>).map(
      (k, e) => MapEntry(k, LocaleContent.fromJson(e as Map<String, dynamic>)),
    ),
    variableSnapshot: Map<String, String>.from(
      json['variable_snapshot'] as Map,
    ),
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$LegalPreviewResultToJson(
  LegalPreviewResult instance,
) => <String, dynamic>{
  'effective_date': ?instance.effectiveDate,
  'issues': instance.issues.map((e) => e.toJson()).toList(),
  'publication_digest': instance.publicationDigest,
  'ready_to_publish': instance.readyToPublish,
  'require_reread': instance.requireReread,
  'slug': instance.slug,
  'translations': instance.translations.map((k, e) => MapEntry(k, e.toJson())),
  'variable_snapshot': instance.variableSnapshot,
  'version': instance.version,
};
