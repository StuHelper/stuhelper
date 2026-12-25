// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'terms.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Terms _$TermsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['accepted', 'document_key', 'documents', 'version'],
    requiredKeys: const ['accepted', 'document_key', 'documents', 'version'],
    disallowNullValues: const [
      'accepted',
      'document_key',
      'documents',
      'version',
    ],
  );
  return Terms(
    accepted: json['accepted'] as bool,
    documentKey: json['document_key'] as String,
    documents: (json['documents'] as List<dynamic>)
        .map((e) => RequiredConsent.fromJson(e as Map<String, dynamic>))
        .toList(),
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$TermsToJson(Terms instance) => <String, dynamic>{
  'accepted': instance.accepted,
  'document_key': instance.documentKey,
  'documents': instance.documents.map((e) => e.toJson()).toList(),
  'version': instance.version,
};
