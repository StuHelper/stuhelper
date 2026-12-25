// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'accept_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AcceptInputBody _$AcceptInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['document_key', 'documents', 'source', 'version'],
    disallowNullValues: const ['document_key', 'source', 'version'],
  );
  return AcceptInputBody(
    documentKey: json['document_key'] as String?,
    documents: (json['documents'] as List<dynamic>?)
        ?.map((e) => AcceptConsentItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    source: AcceptInputBody._read_source(json['source']),
    version: json['version'] as String?,
  );
}

Map<String, dynamic> _$AcceptInputBodyToJson(AcceptInputBody instance) =>
    <String, dynamic>{
      'document_key': ?instance.documentKey,
      'documents': ?instance.documents?.map((e) => e.toJson()).toList(),
      'source': ?AcceptInputBody._write_source(instance.source),
      'version': ?instance.version,
    };
