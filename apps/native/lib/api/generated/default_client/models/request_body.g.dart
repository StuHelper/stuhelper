// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'request_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RequestBody _$RequestBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['category', 'kind', 'reason'],
    requiredKeys: const ['kind', 'reason'],
    disallowNullValues: const ['category', 'kind', 'reason'],
  );
  return RequestBody(
    category: json['category'] as String?,
    kind: RequestBody._read_kind(json['kind']),
    reason: json['reason'] as String,
  );
}

Map<String, dynamic> _$RequestBodyToJson(RequestBody instance) =>
    <String, dynamic>{
      'category': ?instance.category,
      'kind': ?RequestBody._write_kind(instance.kind),
      'reason': instance.reason,
    };
