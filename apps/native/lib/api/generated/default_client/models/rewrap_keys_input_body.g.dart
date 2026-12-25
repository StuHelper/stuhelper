// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'rewrap_keys_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RewrapKeysInputBody _$RewrapKeysInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['after', 'limit', 'reason'],
    disallowNullValues: const ['after', 'limit', 'reason'],
  );
  return RewrapKeysInputBody(
    after: json['after'] as String?,
    limit: RewrapKeysInputBody._read_limit(json['limit']),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$RewrapKeysInputBodyToJson(
  RewrapKeysInputBody instance,
) => <String, dynamic>{
  'after': ?instance.after,
  'limit': ?RewrapKeysInputBody._write_limit(instance.limit),
  'reason': ?instance.reason,
};
