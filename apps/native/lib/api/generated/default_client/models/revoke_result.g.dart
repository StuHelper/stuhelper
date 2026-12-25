// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'revoke_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RevokeResult _$RevokeResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['revoked'],
    requiredKeys: const ['revoked'],
    disallowNullValues: const ['revoked'],
  );
  return RevokeResult(revoked: RevokeResult._read_revoked(json['revoked']));
}

Map<String, dynamic> _$RevokeResultToJson(RevokeResult instance) =>
    <String, dynamic>{
      'revoked': ?RevokeResult._write_revoked(instance.revoked),
    };
